package harness

import (
	"errors"

	"solomast/internal/platform/clock"
	"solomast/internal/providers/llm"
)

// ProviderFactory constructs an LLM protocol adapter for a transient invocation.
type ProviderFactory func(cfg llm.ProviderConfig) (llm.Provider, error)

// Option customizes optional runtime collaborators on harness.Service.
type Option func(*Service)

// WithIdeaReader attaches read-only workspace idea access for the tool gateway.
func WithIdeaReader(r IdeaReader) Option {
	return func(s *Service) { s.ideas = r }
}

// WithProjectReader attaches read-only workspace project access for the tool gateway.
func WithProjectReader(r ProjectReader) Option {
	return func(s *Service) { s.projects = r }
}

// WithWebSearcher configures the public web search implementation for research runs.
func WithWebSearcher(w WebSearcher) Option {
	return func(s *Service) { s.searcher = w }
}

// WithResearchTaskQueue connects background idea research to the River-backed task center.
func WithResearchTaskQueue(q ResearchTaskQueue) Option {
	return func(s *Service) { s.taskQueue = q }
}

// WithStreamSink attaches an SSE event sink for streaming harness output deltas.
func WithStreamSink(sink StreamSink) Option {
	return func(s *Service) { s.stream = sink }
}

// WithProviderFactory overrides the upstream LLM provider factory (useful for local stub servers).
func WithProviderFactory(fn ProviderFactory) Option {
	return func(s *Service) { s.providerFactory = fn }
}

// WithRunner replaces the default native Go Agent Harness loop with a custom Runner.
func WithRunner(r Runner) Option {
	return func(s *Service) { s.runner = r }
}

// WithAutoCompactTokens overrides the estimated active token threshold triggering automatic compaction.
func WithAutoCompactTokens(threshold int) Option {
	return func(s *Service) { s.autoCompactThreshold = threshold }
}

// Service orchestrates AI model profiles, budget enforcement, usage accounting,
// restricted read-only tool execution, private sessions, and background idea research.
type Service struct {
	store                Store
	access               AccessChecker
	secrets              SecretAuthorizer
	secretResolver       SecretResolver
	clock                clock.Clock
	ideas                IdeaReader
	projects             ProjectReader
	searcher             WebSearcher
	taskQueue            ResearchTaskQueue
	stream               StreamSink
	providerFactory      ProviderFactory
	runner               Runner
	autoCompactThreshold int
}

// New constructs a harness Service with explicit dependencies and safe defaults.
func New(store Store, access AccessChecker, secrets SecretAuthorizer, clk clock.Clock, opts ...Option) (*Service, error) {
	if store == nil {
		return nil, errors.New("harness store is required")
	}
	if access == nil {
		return nil, errors.New("harness access checker is required")
	}
	if secrets == nil {
		return nil, errors.New("harness secret authorizer is required")
	}
	if clk == nil {
		clk = clock.Real()
	}

	svc := &Service{
		store:                store,
		access:               access,
		secrets:              secrets,
		clock:                clk,
		searcher:             NewPublicWebSearcher(nil),
		providerFactory:      llm.NewProvider,
		autoCompactThreshold: defaultAutoCompactTokens,
	}
	if resolver, ok := secrets.(SecretResolver); ok {
		svc.secretResolver = resolver
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	if svc.runner == nil {
		svc.runner = &NativeRunner{svc: svc}
	}
	return svc, nil
}
