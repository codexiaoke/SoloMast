package dev.solomast.config;

import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.net.HttpURLConnection;
import java.net.URI;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;

/** Single-service reader for Java 17+ and Jackson 2. The caller owns the watch thread. */
public final class SoloMastConfig {
    public record Item(String name, String format, String content) {}
    public record Snapshot(String version, boolean unchanged, int pollSeconds, List<Item> files) {}

    private final URI endpoint;
    private final String token;
    private final ObjectMapper mapper = new ObjectMapper();

    public SoloMastConfig(URI endpoint, String token) {
        boolean local = "http".equals(endpoint.getScheme())
                && List.of("localhost", "127.0.0.1", "[::1]").contains(endpoint.getHost());
        if ((!local && !"https".equals(endpoint.getScheme())) || endpoint.getHost() == null
                || endpoint.getUserInfo() != null || endpoint.getQuery() != null || endpoint.getFragment() != null
                || !endpoint.getPath().endsWith("/config-runtime") || token == null || token.isBlank()) {
            throw new IllegalArgumentException("Invalid SoloMast endpoint or token");
        }
        this.endpoint = endpoint;
        this.token = token;
    }

    private Snapshot request(String action, String version) throws IOException {
        var connection = (HttpURLConnection) endpoint.toURL().openConnection();
        try {
            connection.setInstanceFollowRedirects(false);
            connection.setConnectTimeout(5000);
            connection.setReadTimeout(15000);
            connection.setRequestMethod("POST");
            connection.setRequestProperty("Authorization", "Bearer " + token);
            connection.setRequestProperty("Content-Type", "application/json");
            connection.setDoOutput(true);
            try (var output = connection.getOutputStream()) {
                mapper.writeValue(output, Map.of("action", action, "version", version));
            }
            int status = connection.getResponseCode();
            if (status == 401 || status == 403) throw new SecurityException("Replace the SoloMast token");
            if (status != 200) throw new IOException("SoloMast HTTP " + status);
            try (var input = connection.getInputStream()) {
                Snapshot snapshot = mapper.readValue(input.readNBytes(8 << 20), Snapshot.class);
                if (snapshot == null || snapshot.files() == null || snapshot.version() == null
                        || !snapshot.version().matches("[0-9a-f]{64}")
                        || snapshot.unchanged() != version.equals(snapshot.version())
                        || snapshot.pollSeconds() < 5 || snapshot.pollSeconds() > 3600) {
                    throw new IOException("Invalid SoloMast snapshot");
                }
                return snapshot;
            }
        } finally {
            connection.disconnect();
        }
    }

    /** Pass an empty version on startup. Ignore files on an unchanged response. */
    public Snapshot pull(String version) throws IOException {
        return request("pull", version);
    }

    /** Call only after the application has validated and installed the snapshot. */
    public void report(String version, boolean applied) throws IOException {
        request(applied ? "applied" : "failed", version);
    }

    /** Blocks until interrupted or revoked. Reject invalid snapshots by throwing before applying them. */
    public void watch(Consumer<Snapshot> apply, Consumer<Exception> onError) throws InterruptedException {
        String current = "";
        boolean pending = false;
        while (!Thread.currentThread().isInterrupted()) {
            int delay = 10;
            try {
                Snapshot next = pull(current);
                delay = next.pollSeconds();
                if (!next.unchanged()) {
                    try {
                        apply.accept(next);
                        current = next.version();
                        pending = true;
                    } catch (RuntimeException rejected) {
                        pending = false;
                        onError.accept(rejected);
                        report(next.version(), false);
                    }
                }
                if (pending) {
                    report(current, true);
                    pending = false;
                }
            } catch (IOException transientFailure) {
                onError.accept(transientFailure);
            }
            Thread.sleep(delay * 1000L);
        }
    }
}
