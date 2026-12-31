// Package id provides typed, lexicographically sortable prefixed identifiers
// (TypeID format: lowercase prefix + "_" + 26-char Crockford base32 UUIDv7).
package id

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

const (
	// alphabet is the TypeID-compatible lowercase Crockford base32 alphabet.
	// Characters are strictly ordered by ASCII value so encoded UUIDv7 strings
	// preserve chronological sort order in PostgreSQL TEXT B-Tree indexes.
	alphabet  = "0123456789abcdefghjkmnpqrstvwxyz"
	suffixLen = 26
)

var decodeTable = buildDecodeTable()

func buildDecodeTable() [256]int8 {
	var t [256]int8
	for i := range t {
		t[i] = -1
	}
	for i := range len(alphabet) {
		t[alphabet[i]] = int8(i)
	}
	return t
}

// WorkspaceID uniquely identifies a SoloMast workspace.
type WorkspaceID string

// UserID uniquely identifies a SoloMast user account.
type UserID string

// IdeaID uniquely identifies an idea in the idea pool.
type IdeaID string

// CategoryID uniquely identifies a workspace-scoped idea category.
type CategoryID string

// ProjectID uniquely identifies a managed project.
type ProjectID string

// DeviceID uniquely identifies a paired host or edge device.
type DeviceID string

// OperationID uniquely identifies a tracked operation across approval, queue, and device receipt.
type OperationID string

// RequestID uniquely identifies a single inbound network request.
type RequestID string

// SessionID uniquely identifies an authenticated user session.
type SessionID string

// EventID uniquely identifies a persisted timeline event.
type EventID string

// AuditID uniquely identifies an immutable security audit log entry.
type AuditID string

// TaskID uniquely identifies a tracked background task in the task center.
type TaskID string

// SecretID uniquely identifies an encrypted credential stored in the secret vault.
type SecretID string

// ModelID uniquely identifies a configured AI model profile.
type ModelID string

// UsageID uniquely identifies an AI token and cost usage record.
type UsageID string

// ConversationID uniquely identifies a cloud Agent Harness session.
type ConversationID string

// MessageID uniquely identifies a persisted turn inside a harness session.
type MessageID string

// ReportID uniquely identifies a versioned Markdown research report attached to an idea.
type ReportID string

// MemoryID uniquely identifies a project memory record.
type MemoryID string

// WorkItemID uniquely identifies a project task, personal task, or inbox entry.
type WorkItemID string

// ProjectSourceID uniquely identifies a linked Git repository, local directory, or service source.
type ProjectSourceID string

// AgentID uniquely identifies a registered external coding agent identity.
type AgentID string

// AgentGrantID uniquely identifies a project-level permission grant for an external agent.
type AgentGrantID string

// AgentReportID uniquely identifies a progress or handover report pushed by an external agent.
type AgentReportID string

// NewWorkspace generates a new prefixed workspace identifier.
func NewWorkspace() WorkspaceID { return WorkspaceID(mustGenerate("wks")) }

// NewUser generates a new prefixed user identifier.
func NewUser() UserID { return UserID(mustGenerate("usr")) }

// NewIdea generates a new prefixed idea identifier.
func NewIdea() IdeaID { return IdeaID(mustGenerate("idea")) }

// NewCategory generates a new prefixed idea category identifier.
func NewCategory() CategoryID { return CategoryID(mustGenerate("icat")) }

// NewProject generates a new prefixed project identifier.
func NewProject() ProjectID { return ProjectID(mustGenerate("prj")) }

// NewDevice generates a new prefixed device identifier.
func NewDevice() DeviceID { return DeviceID(mustGenerate("dev")) }

// NewOperation generates a new prefixed operation identifier.
func NewOperation() OperationID { return OperationID(mustGenerate("opr")) }

// NewRequest generates a new prefixed request identifier.
func NewRequest() RequestID { return RequestID(mustGenerate("req")) }

// NewSession generates a new prefixed session identifier.
func NewSession() SessionID { return SessionID(mustGenerate("ses")) }

// NewEvent generates a new prefixed timeline event identifier.
func NewEvent() EventID { return EventID(mustGenerate("evt")) }

// NewAudit generates a new prefixed audit log identifier.
func NewAudit() AuditID { return AuditID(mustGenerate("aud")) }

// NewTask generates a new prefixed background task identifier.
func NewTask() TaskID { return TaskID(mustGenerate("tsk")) }

// NewSecret generates a new prefixed secret vault identifier.
func NewSecret() SecretID { return SecretID(mustGenerate("sec")) }

// NewModel generates a new prefixed AI model profile identifier.
func NewModel() ModelID { return ModelID(mustGenerate("mdl")) }

// NewUsage generates a new prefixed AI usage record identifier.
func NewUsage() UsageID { return UsageID(mustGenerate("usg")) }

// NewConversation generates a new prefixed harness conversation identifier.
func NewConversation() ConversationID { return ConversationID(mustGenerate("cnv")) }

// NewMessage generates a new prefixed harness message identifier.
func NewMessage() MessageID { return MessageID(mustGenerate("msg")) }

// NewReport generates a new prefixed research report identifier.
func NewReport() ReportID { return ReportID(mustGenerate("rpt")) }

// NewMemory generates a new prefixed project memory identifier.
func NewMemory() MemoryID { return MemoryID(mustGenerate("mem")) }

// NewWorkItem generates a new prefixed work item identifier.
func NewWorkItem() WorkItemID { return WorkItemID(mustGenerate("wit")) }

// NewProjectSource generates a new prefixed project source identifier.
func NewProjectSource() ProjectSourceID { return ProjectSourceID(mustGenerate("psrc")) }

// NewAgent generates a new prefixed external agent identifier.
func NewAgent() AgentID { return AgentID(mustGenerate("agt")) }

// NewAgentGrant generates a new prefixed agent project grant identifier.
func NewAgentGrant() AgentGrantID { return AgentGrantID(mustGenerate("agrt")) }

// NewAgentReport generates a new prefixed agent report identifier.
func NewAgentReport() AgentReportID { return AgentReportID(mustGenerate("arep")) }

// ParseWorkspace validates that raw is a well-formed workspace TypeID.
func ParseWorkspace(raw string) (WorkspaceID, error) {
	if err := validate(raw, "wks"); err != nil {
		return "", err
	}
	return WorkspaceID(raw), nil
}

// ParseUser validates that raw is a well-formed user TypeID.
func ParseUser(raw string) (UserID, error) {
	if err := validate(raw, "usr"); err != nil {
		return "", err
	}
	return UserID(raw), nil
}

// ParseIdea validates that raw is a well-formed idea TypeID.
func ParseIdea(raw string) (IdeaID, error) {
	if err := validate(raw, "idea"); err != nil {
		return "", err
	}
	return IdeaID(raw), nil
}

// ParseCategory validates that raw is a well-formed idea category TypeID.
func ParseCategory(raw string) (CategoryID, error) {
	if err := validate(raw, "icat"); err != nil {
		return "", err
	}
	return CategoryID(raw), nil
}

// ParseProject validates that raw is a well-formed project TypeID.
func ParseProject(raw string) (ProjectID, error) {
	if err := validate(raw, "prj"); err != nil {
		return "", err
	}
	return ProjectID(raw), nil
}

// ParseDevice validates that raw is a well-formed device TypeID.
func ParseDevice(raw string) (DeviceID, error) {
	if err := validate(raw, "dev"); err != nil {
		return "", err
	}
	return DeviceID(raw), nil
}

// ParseOperation validates that raw is a well-formed operation TypeID.
func ParseOperation(raw string) (OperationID, error) {
	if err := validate(raw, "opr"); err != nil {
		return "", err
	}
	return OperationID(raw), nil
}

// ParseSession validates that raw is a well-formed session TypeID.
func ParseSession(raw string) (SessionID, error) {
	if err := validate(raw, "ses"); err != nil {
		return "", err
	}
	return SessionID(raw), nil
}

// ParseEvent validates that raw is a well-formed timeline event TypeID.
func ParseEvent(raw string) (EventID, error) {
	if err := validate(raw, "evt"); err != nil {
		return "", err
	}
	return EventID(raw), nil
}

// ParseAudit validates that raw is a well-formed audit log TypeID.
func ParseAudit(raw string) (AuditID, error) {
	if err := validate(raw, "aud"); err != nil {
		return "", err
	}
	return AuditID(raw), nil
}

// ParseTask validates that raw is a well-formed background task TypeID.
func ParseTask(raw string) (TaskID, error) {
	if err := validate(raw, "tsk"); err != nil {
		return "", err
	}
	return TaskID(raw), nil
}

// ParseSecret validates that raw is a well-formed secret vault TypeID.
func ParseSecret(raw string) (SecretID, error) {
	if err := validate(raw, "sec"); err != nil {
		return "", err
	}
	return SecretID(raw), nil
}

// ParseModel validates that raw is a well-formed AI model profile TypeID.
func ParseModel(raw string) (ModelID, error) {
	if err := validate(raw, "mdl"); err != nil {
		return "", err
	}
	return ModelID(raw), nil
}

// ParseUsage validates that raw is a well-formed AI usage record TypeID.
func ParseUsage(raw string) (UsageID, error) {
	if err := validate(raw, "usg"); err != nil {
		return "", err
	}
	return UsageID(raw), nil
}

// ParseConversation validates that raw is a well-formed harness conversation TypeID.
func ParseConversation(raw string) (ConversationID, error) {
	if err := validate(raw, "cnv"); err != nil {
		return "", err
	}
	return ConversationID(raw), nil
}

// ParseMessage validates that raw is a well-formed harness message TypeID.
func ParseMessage(raw string) (MessageID, error) {
	if err := validate(raw, "msg"); err != nil {
		return "", err
	}
	return MessageID(raw), nil
}

// ParseReport validates that raw is a well-formed research report TypeID.
func ParseReport(raw string) (ReportID, error) {
	if err := validate(raw, "rpt"); err != nil {
		return "", err
	}
	return ReportID(raw), nil
}

// ParseMemory validates that raw is a well-formed project memory TypeID.
func ParseMemory(raw string) (MemoryID, error) {
	if err := validate(raw, "mem"); err != nil {
		return "", err
	}
	return MemoryID(raw), nil
}

// ParseWorkItem validates that raw is a well-formed work item TypeID.
func ParseWorkItem(raw string) (WorkItemID, error) {
	if err := validate(raw, "wit"); err != nil {
		return "", err
	}
	return WorkItemID(raw), nil
}

// ParseProjectSource validates that raw is a well-formed project source TypeID.
func ParseProjectSource(raw string) (ProjectSourceID, error) {
	if err := validate(raw, "psrc"); err != nil {
		return "", err
	}
	return ProjectSourceID(raw), nil
}

// ParseAgent validates that raw is a well-formed external agent TypeID.
func ParseAgent(raw string) (AgentID, error) {
	if err := validate(raw, "agt"); err != nil {
		return "", err
	}
	return AgentID(raw), nil
}

// ParseAgentGrant validates that raw is a well-formed agent grant TypeID.
func ParseAgentGrant(raw string) (AgentGrantID, error) {
	if err := validate(raw, "agrt"); err != nil {
		return "", err
	}
	return AgentGrantID(raw), nil
}

// ParseAgentReport validates that raw is a well-formed agent report TypeID.
func ParseAgentReport(raw string) (AgentReportID, error) {
	if err := validate(raw, "arep"); err != nil {
		return "", err
	}
	return AgentReportID(raw), nil
}

// String returns the canonical string representation.
func (v WorkspaceID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v WorkspaceID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v UserID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v UserID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v IdeaID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v IdeaID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v CategoryID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v CategoryID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v ProjectID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v ProjectID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v DeviceID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v DeviceID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v OperationID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v OperationID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v RequestID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v RequestID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v SessionID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v SessionID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v EventID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v EventID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v AuditID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v AuditID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v TaskID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v TaskID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v SecretID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v SecretID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v ModelID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v ModelID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v UsageID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v UsageID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v ConversationID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v ConversationID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v MessageID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v MessageID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v ReportID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v ReportID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v MemoryID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v MemoryID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v WorkItemID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v WorkItemID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v ProjectSourceID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v ProjectSourceID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v AgentID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v AgentID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v AgentGrantID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v AgentGrantID) IsZero() bool { return v == "" }

// String returns the canonical string representation.
func (v AgentReportID) String() string { return string(v) }

// IsZero reports whether the identifier is empty.
func (v AgentReportID) IsZero() bool { return v == "" }

func mustGenerate(prefix string) string {
	u, err := uuid.NewV7()
	if err != nil {
		// uuid.NewV7 only fails if the OS CSPRNG is broken, which is unrecoverable.
		panic(fmt.Sprintf("generate uuidv7: %v", err))
	}
	return prefix + "_" + encodeUUID(u)
}

func validate(raw, expectedPrefix string) error {
	prefix, suffix, ok := strings.Cut(raw, "_")
	if !ok || prefix != expectedPrefix {
		return fmt.Errorf("invalid %s id prefix", expectedPrefix)
	}
	if len(suffix) != suffixLen {
		return fmt.Errorf("invalid %s id length", expectedPrefix)
	}
	// First base32 character encodes only the top 3 bits of the 128-bit UUID (values 0..7).
	if decodeTable[suffix[0]] < 0 || decodeTable[suffix[0]] > 7 {
		return fmt.Errorf("invalid %s id encoding", expectedPrefix)
	}
	for i := 1; i < len(suffix); i++ {
		if decodeTable[suffix[i]] < 0 {
			return fmt.Errorf("invalid %s id character", expectedPrefix)
		}
	}
	return nil
}

// encodeUUID encodes 16 bytes into 26 base32 characters (130 bits, with 2 leading zero bits)
// per the TypeID specification.
func encodeUUID(b [16]byte) string {
	var out [suffixLen]byte
	out[0] = alphabet[(b[0]&224)>>5]
	out[1] = alphabet[b[0]&31]
	out[2] = alphabet[(b[1]&248)>>3]
	out[3] = alphabet[((b[1]&7)<<2)|((b[2]&192)>>6)]
	out[4] = alphabet[(b[2]&62)>>1]
	out[5] = alphabet[((b[2]&1)<<4)|((b[3]&240)>>4)]
	out[6] = alphabet[((b[3]&15)<<1)|((b[4]&128)>>7)]
	out[7] = alphabet[(b[4]&124)>>2]
	out[8] = alphabet[((b[4]&3)<<3)|((b[5]&224)>>5)]
	out[9] = alphabet[b[5]&31]
	out[10] = alphabet[(b[6]&248)>>3]
	out[11] = alphabet[((b[6]&7)<<2)|((b[7]&192)>>6)]
	out[12] = alphabet[(b[7]&62)>>1]
	out[13] = alphabet[((b[7]&1)<<4)|((b[8]&240)>>4)]
	out[14] = alphabet[((b[8]&15)<<1)|((b[9]&128)>>7)]
	out[15] = alphabet[(b[9]&124)>>2]
	out[16] = alphabet[((b[9]&3)<<3)|((b[10]&224)>>5)]
	out[17] = alphabet[b[10]&31]
	out[18] = alphabet[(b[11]&248)>>3]
	out[19] = alphabet[((b[11]&7)<<2)|((b[12]&192)>>6)]
	out[20] = alphabet[(b[12]&62)>>1]
	out[21] = alphabet[((b[12]&1)<<4)|((b[13]&240)>>4)]
	out[22] = alphabet[((b[13]&15)<<1)|((b[14]&128)>>7)]
	out[23] = alphabet[(b[14]&124)>>2]
	out[24] = alphabet[((b[14]&3)<<3)|((b[15]&224)>>5)]
	out[25] = alphabet[b[15]&31]
	return string(out[:])
}

// DocumentID identifies a project document record.
type DocumentID string

// NewDocument allocates a scoped TypeID.
func NewDocument() DocumentID { return DocumentID(mustGenerate("doc")) }

// String returns the canonical identifier.
func (v DocumentID) String() string { return string(v) }

// ParseDocument validates a document identifier.
func ParseDocument(value string) (DocumentID, error) {
	if err := validate(value, "doc"); err != nil {
		return "", err
	}
	return DocumentID(value), nil
}

// DocumentVersionID identifies a project documentversion record.
type DocumentVersionID string

// NewDocumentVersion allocates a scoped TypeID.
func NewDocumentVersion() DocumentVersionID { return DocumentVersionID(mustGenerate("dvr")) }

// String returns the canonical identifier.
func (v DocumentVersionID) String() string { return string(v) }

// DocumentReviewID identifies a project documentreview record.
type DocumentReviewID string

// NewDocumentReview allocates a scoped TypeID.
func NewDocumentReview() DocumentReviewID { return DocumentReviewID(mustGenerate("drv")) }

// String returns the canonical identifier.
func (v DocumentReviewID) String() string { return string(v) }

// ParseDocumentReview validates a documentreview identifier.
func ParseDocumentReview(value string) (DocumentReviewID, error) {
	if err := validate(value, "drv"); err != nil {
		return "", err
	}
	return DocumentReviewID(value), nil
}

// NewConnection generates a service connection identifier.
func NewConnection() string { return mustGenerate("con") }

// NewConfigChange identifies a publication or a pending review.
func NewConfigChange() string { return mustGenerate("cfg") }

// NewConfigClient identifies one runtime reader independently of its bearer.
func NewConfigClient() string { return mustGenerate("cfr") }

// NewAppInstance isolates the device-side Compose project from display names.
func NewAppInstance() string { return mustGenerate("app") }

// NewAppSource identifies a workspace catalog independently of its address.
func NewAppSource() string { return mustGenerate("src") }

// NewFeedbackPortal allocates a project feedback portal identifier.
func NewFeedbackPortal() string { return mustGenerate("fbp") }

// NewFeedback allocates a feedback item identifier.
func NewFeedback() string { return mustGenerate("fbk") }

// ValidFeedback validates a feedback item identifier.
func ValidFeedback(value string) bool { return validate(value, "fbk") == nil }

// NewHosting identifies a managed resource independently of its name or server.
func NewHosting() string { return mustGenerate("web") }

// ValidHosting limits identifiers used in device paths to canonical TypeIDs.
func ValidHosting(s string) bool { return validate(s, "web") == nil }

// NewNotification allocates an in-app notification message identifier.
func NewNotification() string { return mustGenerate("ntf") }

// ValidNotification validates an in-app notification message identifier.
func ValidNotification(value string) bool { return validate(value, "ntf") == nil }

// NewNotifyChannel allocates a workspace notification channel identifier.
func NewNotifyChannel() string { return mustGenerate("nch") }

// ValidNotifyChannel validates a workspace notification channel identifier.
func ValidNotifyChannel(value string) bool { return validate(value, "nch") == nil }

// NewNotifyDelivery allocates an external notification delivery identifier.
func NewNotifyDelivery() string { return mustGenerate("ndl") }

// ValidNotifyDelivery validates an external notification delivery identifier.
func ValidNotifyDelivery(value string) bool { return validate(value, "ndl") == nil }

// NewErrorSource allocates a project error tracking source identifier.
func NewErrorSource() string { return mustGenerate("esrc") }

// NewErrorIssue allocates an aggregated error issue identifier.
func NewErrorIssue() string { return mustGenerate("eiss") }

// ValidErrorIssue validates an aggregated error issue identifier.
func ValidErrorIssue(value string) bool { return validate(value, "eiss") == nil }

// NewErrorEvent allocates an individual error event occurrence identifier.
func NewErrorEvent() string { return mustGenerate("eevt") }

// NewInvitation allocates a workspace invitation identifier.
func NewInvitation() string { return mustGenerate("inv") }

// ValidInvitation validates a workspace invitation identifier.
func ValidInvitation(value string) bool { return validate(value, "inv") == nil }

// NewMemberGroup allocates a workspace member group identifier.
func NewMemberGroup() string { return mustGenerate("grp") }

// ValidMemberGroup validates a workspace member group identifier.
func ValidMemberGroup(value string) bool { return validate(value, "grp") == nil }

// NewProjectRoleAssignment allocates a project RBAC role assignment identifier.
func NewProjectRoleAssignment() string { return mustGenerate("pra") }

// ValidProjectRoleAssignment validates a project RBAC role assignment identifier.
func ValidProjectRoleAssignment(value string) bool { return validate(value, "pra") == nil }

// NewProjectPermissionOverride allocates a per-user project permission override identifier.
func NewProjectPermissionOverride() string { return mustGenerate("ppo") }

// ValidProjectPermissionOverride validates a per-user project permission override identifier.
func ValidProjectPermissionOverride(value string) bool { return validate(value, "ppo") == nil }

// NewDistributionApp allocates an application distribution identifier.
func NewDistributionApp() string { return mustGenerate("dapp") }

// ValidDistributionApp validates an application distribution identifier.
func ValidDistributionApp(value string) bool { return validate(value, "dapp") == nil }

// NewDistributionRelease allocates an application release identifier.
func NewDistributionRelease() string { return mustGenerate("drel") }

// ValidDistributionRelease validates an application release identifier.
func ValidDistributionRelease(value string) bool { return validate(value, "drel") == nil }

// NewDistributionFile allocates a release artifact file identifier.
func NewDistributionFile() string { return mustGenerate("dfil") }

// ValidDistributionFile validates a release artifact file identifier.
func ValidDistributionFile(value string) bool { return validate(value, "dfil") == nil }

// NewAnalyticsSource allocates a project telemetry source identifier.
func NewAnalyticsSource() string { return mustGenerate("asrc") }

// ValidAnalyticsSource validates a project telemetry source identifier.
func ValidAnalyticsSource(value string) bool { return validate(value, "asrc") == nil }

// NewAnalyticsEvent allocates a product telemetry event identifier.
func NewAnalyticsEvent() string { return mustGenerate("aevt") }

// ValidAnalyticsEvent validates a product telemetry event identifier.
func ValidAnalyticsEvent(value string) bool { return validate(value, "aevt") == nil }

// NewLogSource allocates a structured log ingest source identifier.
func NewLogSource() string { return mustGenerate("lsrc") }

// ValidLogSource validates a structured log ingest source identifier.
func ValidLogSource(value string) bool { return validate(value, "lsrc") == nil }

// NewLogEntry allocates a structured log entry identifier.
func NewLogEntry() string { return mustGenerate("log") }

// ValidLogEntry validates a structured log entry identifier.
func ValidLogEntry(value string) bool { return validate(value, "log") == nil }

// NewWorkspaceBackup allocates a workspace backup snapshot identifier.
func NewWorkspaceBackup() string { return mustGenerate("wbkp") }

// ValidWorkspaceBackup validates a workspace backup snapshot identifier.
func ValidWorkspaceBackup(value string) bool { return validate(value, "wbkp") == nil }

// NewBackupSchedule allocates a workspace backup schedule identifier.
func NewBackupSchedule() string { return mustGenerate("bsch") }

// ValidBackupSchedule validates a workspace backup schedule identifier.
func ValidBackupSchedule(value string) bool { return validate(value, "bsch") == nil }

// NewTopologyResource identifies a manually recorded external resource.
func NewTopologyResource() string { return mustGenerate("res") }

// NewTopologyLink identifies a manual dependency independently of its endpoints.
func NewTopologyLink() string { return mustGenerate("lnk") }

// NewVirtualNetwork identifies a workspace network independently of its EasyTier name.
func NewVirtualNetwork() string { return mustGenerate("vnet") }

// NewNetworkMember identifies a single approved device enrollment.
func NewNetworkMember() string { return mustGenerate("vnm") }

// ValidNetworkMember checks a member ID before it crosses the local control boundary.
func ValidNetworkMember(value string) bool { return validate(value, "vnm") == nil }

// NewDriftItem identifies an observation independently of the resource's display name.
func NewDriftItem() string { return mustGenerate("drf") }
