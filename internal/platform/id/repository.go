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

// NewPullRequest identifies a same-repository pull request.
func NewPullRequest() string { return mustGenerate("pr") }

// ValidPullRequest checks the identifier for a same-repository pull request.
func ValidPullRequest(raw string) bool { return validate(raw, "pr") == nil }

// NewPullRevision identifies one pair of reviewed branch tips.
func NewPullRevision() string { return mustGenerate("prv") }

// ValidPullRevision checks the identifier for one pair of reviewed branch tips.
func ValidPullRevision(raw string) bool { return validate(raw, "prv") == nil }

// NewPRReview identifies a review on a pull revision.
func NewPRReview() string { return mustGenerate("prw") }

// ValidPRReview checks the identifier for a review on a pull revision.
func ValidPRReview(raw string) bool { return validate(raw, "prw") == nil }

// NewPRThread identifies a pull request discussion.
func NewPRThread() string { return mustGenerate("prt") }

// ValidPRThread checks the identifier for a pull request discussion.
func ValidPRThread(raw string) bool { return validate(raw, "prt") == nil }

// NewPRComment identifies one message in a discussion.
func NewPRComment() string { return mustGenerate("prc") }

// ValidPRComment checks the identifier for one message in a discussion.
func ValidPRComment(raw string) bool { return validate(raw, "prc") == nil }

// NewPRCheck identifies a named head check.
func NewPRCheck() string { return mustGenerate("pck") }

// ValidPRCheck checks the identifier for a named head check.
func ValidPRCheck(raw string) bool { return validate(raw, "pck") == nil }

// NewGitRelease identifies a release snapshot.
func NewGitRelease() string { return mustGenerate("rel") }

// ValidGitRelease checks a Git release snapshot identifier.
func ValidGitRelease(raw string) bool { return validate(raw, "rel") == nil }

// NewGitAttachment identifies a release attachment.
func NewGitAttachment() string { return mustGenerate("att") }

// ValidGitAttachment checks a Git release attachment identifier.
func ValidGitAttachment(raw string) bool { return validate(raw, "att") == nil }

// NewGitWebhook identifies a webhook subscription.
func NewGitWebhook() string { return mustGenerate("whk") }

// ValidGitWebhook checks a Git webhook subscription identifier.
func ValidGitWebhook(raw string) bool { return validate(raw, "whk") == nil }

// NewGitWebhookDelivery identifies a webhook delivery across attempts.
func NewGitWebhookDelivery() string { return mustGenerate("whd") }

// ValidGitWebhookDelivery checks a Git webhook delivery identifier.
func ValidGitWebhookDelivery(raw string) bool { return validate(raw, "whd") == nil }

// NewGitMirror identifies a single direction of repository replication.
func NewGitMirror() string { return mustGenerate("mir") }

// ValidGitMirror rejects identifiers from other resource types.
func ValidGitMirror(raw string) bool { return validate(raw, "mir") == nil }

// NewGitBackup identifies one repository recovery point.
func NewGitBackup() string { return mustGenerate("bkp") }

// ValidGitBackup rejects malformed and unrelated resource identifiers.
func ValidGitBackup(raw string) bool { return validate(raw, "bkp") == nil }
