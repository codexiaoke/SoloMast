package connections

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"time"

	"solomast/internal/access"
	"solomast/internal/platform/webspec"
)

// PresentACME writes only order-specific TXT values through a pinned, tested binding.
// An existing record never belongs to this order, even when the value matches.
func (s *Service) PresentACME(ctx context.Context, a access.VaultActor, v webspec.Spec, rows []webspec.HTTPProof) (func() error, error) {
	if v.Kind != "certificate" || v.Type != "acme" || v.Validation != "dns" || v.Validate() != nil {
		return nil, invalid()
	}
	write, err := s.dnsWriter(ctx, a, v.ConnectionID, v.ConnectionRevision)
	if err != nil {
		return nil, err
	}
	cleanup, err := stageTXT(ctx, v, rows, write)
	if err != nil {
		return cleanup, err
	}
	// Avoid consuming a validation attempt before recursive resolvers can see the new records.
	wait, cancel := context.WithTimeout(ctx, 85*time.Second)
	defer cancel()
	for _, row := range rows {
		for {
			values, e := net.DefaultResolver.LookupTXT(wait, "_acme-challenge."+row.Host+".")
			if e == nil && slices.Contains(values, row.Value) {
				break
			}
			select {
			case <-wait.Done():
				return cleanup, dnsError()
			case <-time.After(3 * time.Second):
			}
		}
	}
	return cleanup, nil
}

func stageTXT(ctx context.Context, v webspec.Spec, rows []webspec.HTTPProof, write dnsWriter) (func() error, error) {
	type created struct {
		d  DNSRecord
		id string
	}
	var owned []created
	cleanup := func() error {
		op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
		defer cancel()
		var err error
		for _, r := range owned {
			_, e := write(op, r.d, r.id)
			err = errors.Join(err, e)
		}
		return err
	}
	for _, row := range rows {
		if !webspec.Hostname(row.Host) || !slices.Contains(v.Hosts, row.Host) && !slices.Contains(v.Hosts, "*."+row.Host) || row.Host != v.DNSZone && !strings.HasSuffix(row.Host, "."+v.DNSZone) || len(row.Value) != 43 {
			return cleanup, invalid()
		}
		d := DNSRecord{Zone: v.DNSZone, Host: "_acme-challenge." + row.Host, Type: "TXT", Target: row.Value}
		id, err := write(ctx, d, "")
		if err != nil {
			return cleanup, err
		}
		if id != "exists" {
			owned = append(owned, created{d, id})
		}
	}
	return cleanup, nil
}
