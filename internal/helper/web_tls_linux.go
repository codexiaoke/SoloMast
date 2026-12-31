package helper

import (
	"os"
	"strings"

	"solomast/internal/platform/webspec"
)

// A durable copy lets the next operation recover if the panel disconnects during validation.
func restoreProof(run runner, g hosted, id string) error {
	path := webRoot + "/state/" + id + ".proof"
	prior, err := os.ReadFile(path) //nolint:gosec // The resource ID was validated before taking the device lock.
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(prior) == 0 {
		prior = nil
	}
	if err = changeSite(run, g, hosted{ID: id, File: "conf"}, prior); err != nil {
		return err
	}
	return os.Remove(path)
}

func prepareProof(run runner, g, old hosted, p webspec.Plan) error {
	if old.ID != "" && old.File != "conf" || g.Engine != p.Gateway.Engine {
		return ErrActionNotAllowed
	}
	file := webRoot + "/sites/" + p.ID + ".conf"
	prior, e := os.ReadFile(file) //nolint:gosec // The resource ID was validated before taking the device lock.
	if old.ID == "" && !os.IsNotExist(e) || old.ID != "" && e != nil {
		return ErrActionNotAllowed
	}
	data, e := p.WithHTTPProofs(string(prior))
	if e != nil {
		return e
	}
	if e = replaceFile(webRoot+"/state/"+p.ID+".proof", prior, 0600); e != nil {
		return e
	}
	return changeSite(run, g, hosted{ID: p.ID, File: "conf"}, []byte(data))
}

func renewSite(run runner, g, old hosted, p webspec.Plan) error {
	if old.File != "conf" || old.Revision != p.Revision || p.Spec.TLS != "acme" || p.CheckCertificate() != nil {
		return ErrActionNotAllowed
	}
	config, e := os.ReadFile(webRoot + "/sites/" + p.ID + ".conf") //nolint:gosec // Only the active revision may receive a replacement key.
	if e != nil || !strings.Contains(string(config), "  ssl_certificate "+p.Folder()+"/chain.pem;") {
		return ErrActionNotAllowed
	}
	// Never reload a mismatched pair. Roll back the chain before reloading the old key.
	return replaceChecked(p.Folder()+"/private.pem", []byte(p.Key), func() error {
		key, err := os.ReadFile(p.Folder() + "/private.pem") //nolint:gosec // The device owns the active revision folder.
		if err != nil {
			return err
		}
		if string(key) != p.Key {
			return reload(run, g)
		}
		return replaceChecked(p.Folder()+"/chain.pem", []byte(p.Certificate), func() error { return reload(run, g) })
	})
}
