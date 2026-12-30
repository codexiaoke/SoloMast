package id

// NewRepository identifies a repository independently of its clone path.
func NewRepository() string { return mustGenerate("repo") }

// ValidRepository checks the identifier before deriving a storage path.
func ValidRepository(raw string) bool { return validate(raw, "repo") == nil }

// NewGitCredential identifies an individual repository credential.
func NewGitCredential() string { return mustGenerate("gcr") }

// ValidGitCredential checks a repository credential identifier.
func ValidGitCredential(raw string) bool { return validate(raw, "gcr") == nil }
