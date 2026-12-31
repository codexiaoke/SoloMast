package helper

import (
	"errors"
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
	if old.File != "conf" || old.Revision != p.Revision || p.Spec.TLS != "acme" && p.Spec.TLS != "certificate" || g.Engine != p.Gateway.Engine || p.CheckCertificate() != nil {
		return ErrActionNotAllowed
	}
	config, e := os.ReadFile(webRoot + "/sites/" + p.ID + ".conf") //nolint:gosec // Only the active revision may receive a replacement key.
	directive := "  ssl_certificate " + p.Folder() + "/chain.pem;"
	if g.Engine == "caddy" {
		directive = "  tls " + p.Folder() + "/chain.pem " + p.Folder() + "/private.pem"
	}
	if e != nil || !strings.Contains(string(config), directive) {
		return ErrActionNotAllowed
	}
	refresh := func() error { return reload(run, g) }
	return replaceActivePair(p.Folder(), p.Key, p.Certificate, refresh, refresh)
}

// Restore both files before retrying a reload. Independent per-file retries could
// reload a mixed key and chain, or reinstall a rejected chain if the key was reused.
func replaceActivePair(folder, key, chain string, activate, recoverGateway func() error) error {
	keyFile, chainFile := folder+"/private.pem", folder+"/chain.pem"
	oldKey, err := os.ReadFile(keyFile) //nolint:gosec // Only the verified active revision folder is passed here.
	if err != nil {
		return err
	}
	oldChain, err := os.ReadFile(chainFile) //nolint:gosec // The chain sits next to the verified private key.
	if err != nil {
		return err
	}
	if err = replaceFile(keyFile, []byte(key), 0600); err != nil {
		return err
	}
	if err = replaceFile(chainFile, []byte(chain), 0600); err != nil {
		return errors.Join(err, replaceFile(keyFile, oldKey, 0600))
	}
	if err = activate(); err == nil {
		return nil
	}
	if rollback := errors.Join(replaceFile(keyFile, oldKey, 0600), replaceFile(chainFile, oldChain, 0600)); rollback != nil {
		return errors.Join(err, rollback)
	}
	return errors.Join(err, recoverGateway())
}
