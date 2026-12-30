package id

// EnvironmentServiceID identifies a single service in one project environment.
type EnvironmentServiceID string

// NewEnvironmentService generates an environment service identifier.
func NewEnvironmentService() EnvironmentServiceID { return EnvironmentServiceID(mustGenerate("esv")) }

// ParseEnvironmentService checks the resource prefix and encoded identifier.
func ParseEnvironmentService(raw string) (EnvironmentServiceID, error) {
	if err := validate(raw, "esv"); err != nil {
		return "", err
	}
	return EnvironmentServiceID(raw), nil
}

// DeploymentID identifies an immutable deployment attempt.
type DeploymentID string

// NewDeployment generates a deployment report identifier.
func NewDeployment() DeploymentID { return DeploymentID(mustGenerate("dpl")) }
