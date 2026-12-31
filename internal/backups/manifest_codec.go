package backups

import "encoding/json"

func marshalManifestJSON(m Manifest) ([]byte, error) {
	return json.Marshal(m)
}
