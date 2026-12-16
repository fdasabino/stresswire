# Stresswire v0.3.0 Developer Preview

Stresswire runs isolated resilience experiments against local development applications and their proxied dependencies. This preview improves the embedded console from first connection through saved evidence.

- **U1 · Onboarding.** Register a service, copy its proxy URL and inspect what happened to the first request. The console sends no automatic upstream probes.
- **U2 · Authoring.** Create fault scenarios and build guided resilience tests with explicit application, fault and recovery assertions. Review the plan before admitting an isolated run.
- **U3 · Results.** Read test intent and recorded outcome separately, page through lightweight run summaries and download authenticated JSON or JUnit reports. Open a retained request only when the console can associate it with the saved evidence.
- **U4 · Console refinement.** A compact navigation shell, clearer editor progress and action placement, more readable summaries, and improved keyboard and narrow-width behavior. Exact recorded durations are available in technical details and exports.

## Known limitations

- The privileged management interface is intended for trusted local development. The Developer Preview does not carry formal B3 beta acceptance or production support.
- Verified resilience requires explicit assertions and attributable proxy evidence. Missing evidence can produce an inconclusive outcome. Application-only passes establish the recorded application assertions. Retry timing is outside this preview.
- Saved reports remain available within the retention limit. Individual traffic events can be absent after eviction, omitted samples or process restart.
- Native assistive-technology sessions and physical touch devices remain unverified. E3, D4 and Finton integration remain deferred.
