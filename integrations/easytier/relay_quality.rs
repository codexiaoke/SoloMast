// Each SoloMast device starts a separate core with one immutable grant. Only
// the approved destination's equal-hop transit choices participate.
use super::{
    AVOID_RELAY_COST, NextHopMap, OspfNextHopInfo, OspfRouteSnapshotLookup, OspfRouteTable,
    PeerGraph,
};
use crate::{config::PeerId, peers::route::RouteInterfaceBox};
use petgraph::{graph::NodeIndex, visit::EdgeRef};
use std::{
    collections::BTreeMap,
    net::Ipv4Addr,
    sync::OnceLock,
    time::{Duration, Instant},
};
use uuid::Uuid;

#[derive(serde::Deserialize)]
struct Policy {
    target: Ipv4Addr,
    relays: BTreeMap<String, url::Url>,
    observe: bool,
}

fn policy() -> Option<&'static Policy> {
    static POLICY: OnceLock<Option<Policy>> = OnceLock::new();
    POLICY
        .get_or_init(|| {
            let data = std::env::var("SOLOMAST_RELAY_POLICY").ok()?;
            let p: Policy = serde_json::from_str(&data).ok()?;
            (p.target.is_private() && (2..=15).contains(&p.relays.len())).then_some(p)
        })
        .as_ref()
}

pub(crate) fn managed_relay(remote: &url::Url) -> bool {
    policy().is_some_and(|p| p.relays.values().any(|url| url == remote))
}

pub(super) fn is_target(lookup: &OspfRouteSnapshotLookup<'_>, peer: PeerId) -> bool {
    let ip = lookup
        .peer_info(peer)
        .and_then(|info| info.ipv4_addr)
        .map(Ipv4Addr::from);
    policy().is_some_and(|p| Some(p.target) == ip)
}

pub(super) fn selection() -> Option<parking_lot::Mutex<Selection>> {
    policy().map(|_| parking_lot::Mutex::new(Selection::default()))
}

#[derive(Debug)]
struct Path {
    name: String,
    key: Vec<u8>,
    cost: i32,
    onward_ms: Option<u32>,
}

#[derive(Debug, Default)]
pub(super) struct Selection {
    target: PeerId,
    version: u32,
    active: PeerId,
    paths: BTreeMap<PeerId, Path>,
    last_poll: Option<Instant>,
    verified_at: Option<Instant>,
    gate: Gate,
    switches: u32,
}

#[derive(Debug, Default)]
struct Gate {
    challenge: Option<Challenge>,
    switched_at: Option<Instant>,
}

#[derive(Debug, Clone, Copy)]
struct Sample {
    peer: PeerId,
    connection: Uuid,
    at: Instant,
    us: u32,
}

#[derive(Debug)]
struct Challenge {
    start: Instant,
    current: Sample,
    other: Sample,
    count: u32,
}

impl Gate {
    fn compare(&mut self, now: Instant, current: Sample, other: Sample) -> &'static str {
        // A tiny absolute gain on LAN or a tiny relative gain on WAN is noise.
        let gain = current.us.saturating_sub(other.us);
        if gain < 20_000 || gain < current.us.div_ceil(5) {
            self.challenge = None;
            return "steady";
        }
        if self
            .switched_at
            .is_some_and(|at| now.duration_since(at) < Duration::from_secs(20))
        {
            self.challenge = None;
            return "cooldown";
        }
        if let Some(c) = &mut self.challenge
            && c.current.connection == current.connection
            && c.other.connection == other.connection
            && current.at.duration_since(c.current.at) < Duration::from_secs(3)
            && other.at.duration_since(c.other.at) < Duration::from_secs(3)
        {
            // Route events can wake the worker more often than actual Pong receipts.
            if current.at > c.current.at && other.at > c.other.at {
                c.count += 1;
                c.current = current;
                c.other = other;
                if c.count >= 5 && now.duration_since(c.start) >= Duration::from_secs(4) {
                    self.challenge = None;
                    self.switched_at = Some(now);
                    return "switched";
                }
            }
        } else {
            self.challenge = Some(Challenge {
                start: now,
                current,
                other,
                count: 1,
            });
        }
        "confirming"
    }
}

#[derive(serde::Serialize)]
pub(super) struct Report {
    relay: String,
    reason: &'static str,
    switches: u32,
    onward: bool,
}

impl Report {
    pub(super) async fn publish(self) {
        // Only unprivileged, explicitly observed sessions enable this private local receipt.
        let _ = tokio::task::spawn_blocking(move || {
            if let Ok(data) = serde_json::to_vec(&self) {
                let _ = std::fs::write("relay-quality.json", data);
            }
        })
        .await;
    }
}

impl Selection {
    pub(super) fn rebuild(
        &mut self,
        graph: &PeerGraph,
        start: NodeIndex,
        dst: NodeIndex,
        lookup: &OspfRouteSnapshotLookup<'_>,
        info: &mut OspfNextHopInfo,
    ) {
        if info.version < self.version {
            return;
        }
        let Some(policy) = policy() else { return };
        let mut paths = BTreeMap::new();
        if info.path_len == 2 {
            // Use the already filtered shortest-hop subgraph. Never manufacture
            // an edge or route around withdrawal, suppression or relay penalties.
            for edge in graph.edges(start) {
                let via = edge.target();
                let id = graph[via];
                let flags = lookup.feature_flags(id);
                if flags.disable_relay_data
                    || flags.is_credential_peer
                    || flags.overlay_owner_peer_id.is_some()
                {
                    continue;
                }
                let Some(peer) = lookup.peer_info(id) else {
                    continue;
                };
                let Some(name) = peer.hostname.as_ref() else {
                    continue;
                };
                if !policy.relays.contains_key(name) || peer.noise_static_pubkey.len() != 32 {
                    continue;
                }
                let Some(link) = graph.find_edge(via, dst) else {
                    continue;
                };
                // Private relays refuse foreign networks, so both legs can
                // carry the same avoid penalty. The subgraph has already
                // removed higher-penalty alternatives.
                let onward = graph[link] % AVOID_RELAY_COST;
                paths.insert(
                    id,
                    Path {
                        name: name.clone(),
                        key: peer.noise_static_pubkey.clone(),
                        cost: ((*edge.weight() + onward) % AVOID_RELAY_COST) as i32,
                        // The upstream calculator also uses 500 for missing reports.
                        onward_ms: (onward > 0 && onward != 500).then_some(onward as u32),
                    },
                );
            }
        }
        if !paths.contains_key(&info.next_hop_peer_id) {
            paths.clear();
        }
        self.version = info.version;
        // Only hold a verified choice across a cost refresh. A new key,
        // withdrawn path, direct link, or stale sample restores native choice.
        let active = paths.get(&self.active).filter(|path| {
            self.target == graph[dst]
                && self
                    .verified_at
                    .is_some_and(|at| at.elapsed() < Duration::from_secs(3))
                && self
                    .paths
                    .get(&self.active)
                    .is_some_and(|old| old.name == path.name && old.key == path.key)
        });
        if let Some(path) = active {
            info.next_hop_peer_id = self.active;
            info.path_latency = path.cost;
            if self.paths.values().all(|p| p.onward_ms.is_some())
                != paths.values().all(|p| p.onward_ms.is_some())
            {
                self.gate.challenge = None;
            }
        } else {
            self.gate = Gate::default();
            self.verified_at = None;
            self.active = info.next_hop_peer_id;
        }
        self.target = graph[dst];
        self.paths = paths;
    }

    pub(super) fn poll(
        &mut self,
        table: &OspfRouteTable,
        iface: &RouteInterfaceBox,
    ) -> Option<Report> {
        let now = Instant::now();
        let p = policy()?;
        if self.paths.is_empty()
            || self
                .last_poll
                .is_some_and(|at| now.duration_since(at) < Duration::from_millis(900))
        {
            return None;
        }
        self.last_poll = Some(now);
        if self.version != table.next_hop_map_version.get() {
            self.gate.challenge = None;
            return None;
        }
        let onward = self.paths.values().all(|path| path.onward_ms.is_some());
        let samples = self
            .paths
            .iter()
            .filter_map(|(&peer, path)| {
                let (connection, at, us) =
                    iface.relay_sample(peer, p.relays.get(&path.name)?, &path.key)?;
                if us == 0 || now.duration_since(at) >= Duration::from_secs(3) {
                    return None;
                }
                let extra = if onward {
                    path.onward_ms?.saturating_mul(1000)
                } else {
                    0
                };
                Some(Sample {
                    peer,
                    connection,
                    at,
                    us: us.saturating_add(extra),
                })
            })
            .collect::<Vec<_>>();
        let reason = self.decide(&table.next_hop_map, now, &samples);
        if !p.observe {
            return None;
        }
        Some(Report {
            relay: self
                .paths
                .get(&self.active)?
                .name
                .strip_prefix("sm-")?
                .to_owned(),
            reason,
            switches: self.switches,
            onward,
        })
    }

    fn decide(&mut self, hops: &NextHopMap, now: Instant, samples: &[Sample]) -> &'static str {
        self.verified_at = None;
        let current = samples.iter().find(|s| s.peer == self.active);
        let other = samples
            .iter()
            .filter(|s| s.peer != self.active)
            .min_by_key(|s| s.us);
        let (Some(&current), Some(&other)) = (current, other) else {
            self.gate.challenge = None;
            return if self.paths.len() < 2 {
                "single"
            } else {
                "sampling"
            };
        };
        let Some(mut hop) = hops.get_mut(&self.target) else {
            self.gate.challenge = None;
            return "sampling";
        };
        if hop.version != self.version || hop.path_len != 2 || hop.next_hop_peer_id != self.active {
            self.gate.challenge = None;
            return "sampling";
        }
        self.verified_at = Some(current.at.min(other.at));
        let reason = self.gate.compare(now, current, other);
        if reason == "switched" {
            self.active = other.peer;
            self.switches = self.switches.saturating_add(1);
            hop.next_hop_peer_id = other.peer;
            hop.path_latency = self.paths[&other.peer].cost;
        }
        reason
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn sample(peer: PeerId, at: Instant, us: u32) -> Sample {
        Sample {
            peer,
            connection: Uuid::from_u128(peer.into()),
            at,
            us,
        }
    }

    #[test]
    fn require_both_margins_and_distinct_pongs() {
        let now = Instant::now();
        let mut gate = Gate::default();
        let low = sample(2, now, 1_000);
        assert_eq!(gate.compare(now, sample(1, now, 20_999), low), "steady");
        assert_eq!(
            gate.compare(now, sample(1, now, 200_000), sample(2, now, 160_001)),
            "steady"
        );
        for i in 0..10 {
            let at = now + Duration::from_millis(500 * i);
            assert_eq!(gate.compare(at, sample(1, at, 100_000), low), "confirming");
        }
        assert_eq!(gate.challenge.unwrap().count, 1);
    }

    #[test]
    fn interruption_and_reconnect_break_the_streak() {
        let now = Instant::now();
        let mut gate = Gate::default();
        for i in 0..12 {
            let at = now + Duration::from_secs(i);
            let mut next = sample(2, at, if i == 3 { 95_000 } else { 80_000 });
            if i >= 7 {
                next.connection = Uuid::from_u128(3);
            }
            let reason = gate.compare(at, sample(1, at, 100_000), next);
            assert_eq!(
                reason,
                match i {
                    3 => "steady",
                    11 => "switched",
                    _ => "confirming",
                }
            );
        }
        for i in [12, 30, 31] {
            let at = now + Duration::from_secs(i);
            let reason = gate.compare(at, sample(2, at, 100_000), sample(1, at, 30_000));
            assert_eq!(reason, if i < 31 { "cooldown" } else { "confirming" });
        }
    }

    #[test]
    fn stale_version_or_direct_path_cannot_be_overwritten() {
        let now = Instant::now();
        let mut state = Selection {
            target: 3,
            version: 4,
            active: 1,
            ..Default::default()
        };
        let hops = NextHopMap::new();
        for (version, path_len, next) in [(5, 2, 1), (4, 1, 3), (4, 2, 2)] {
            hops.insert(
                3,
                OspfNextHopInfo {
                    next_hop_peer_id: next,
                    path_latency: 42,
                    path_len,
                    version,
                },
            );
            for i in 0..6 {
                let at = now + Duration::from_secs(i);
                let samples = [sample(1, at, 90_000), sample(2, at, 30_000)];
                assert_eq!(state.decide(&hops, at, &samples), "sampling");
            }
            assert!(state.gate.challenge.is_none());
            assert_eq!(state.switches, 0);
            assert_eq!(hops.get(&3).unwrap().next_hop_peer_id, next);
        }
    }
}
