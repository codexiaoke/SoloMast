package id

// NewRepository identifies a repository independently of its clone path.
func NewRepository() string { return mustGenerate("repo") }

// ValidRepository checks the identifier before deriving a storage path.
func ValidRepository(raw string) bool { return validate(raw, "repo") == nil }

// NewGitCredential identifies an individual repository credential.
func NewGitCredential() string { return mustGenerate("gcr") }

// ValidGitCredential checks a repository credential identifier.
func ValidGitCredential(raw string) bool { return validate(raw, "gcr") == nil }

// NewGitImport identifies a repository migration across execution attempts.
func NewGitImport() string { return mustGenerate("imp") }

// ValidGitImport checks the public import identifier.
func ValidGitImport(raw string) bool { return validate(raw, "imp") == nil }

// NewGitGrant identifies one independent repository authorization.
func NewGitGrant() string { return mustGenerate("grt") }

// ValidGitGrant checks a repository grant identifier.
func ValidGitGrant(raw string) bool { return validate(raw, "grt") == nil }

// NewGitProtectionRule identifies a rule independently of its branch pattern.
func NewGitProtectionRule() string { return mustGenerate("bpr") }

// ValidGitProtectionRule checks a branch protection rule identifier.
func ValidGitProtectionRule(raw string) bool { return validate(raw, "bpr") == nil }
