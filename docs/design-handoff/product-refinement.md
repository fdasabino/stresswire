# U4 console refinement

The base console and the U1, U2 and U3 visual review packages show where the same interaction gets different treatment. The desktop rail and IBM Plex type make the console recognizable. At 390 px, the U3 header takes about 211 CSS pixels before page content. Scenarios repeats the catalog as a table and an activation grid. Request inspection follows the traffic list on compact screens. Run history and the assertion editor make operators scroll past repeated labels to reach the next decision.

## Shared direction

Keep the seven destinations in their existing order and keep the green rail, IBM Plex Sans for reading and IBM Plex Mono for identifiers and measurements. Use a short process bar and align the primary action with the page heading. Within a section, use underlined navigation links for peer views and reserve filled buttons for primary actions. Keep explicit session and connection text visible on compact screens.

Use the existing page headings, native controls, notices, cards, dialogs and tables. Group related information inside one surface, separate rows with rules and bring status and actions into the row they describe. Use the same input boundaries and focus outline across pages. Keep help associated with its field, announce connection transitions and preserve keyboard focus through route changes and dialog dismissal.

## Workflow application

| Workflow | Refinement |
| --- | --- |
| Authenticate and orient | Put the code field first and place the terminal command beside it on desktop and below it on compact screens. Keep session duration, recovery and logout visible. |
| Route a dependency | Keep service setup and routing evidence together. Put the saved routing URL, service actions and latest observation in the places an operator checks them. |
| Configure faults | Keep state, target, rules and activation together in one scenario catalog row. Retain the live activation and revision checks. |
| Observe and inspect | Let traffic occupy the workspace until a request is selected. Bring the selected completion above the list at compact widths. Lead with the HTTP outcome, injection and dispatch evidence. |
| Author and review resilience | Show progress beside the step selector, keep the assertion and its fields together, and use compact labelled records for results. Preserve the separation of intent, outcome and sampled evidence. |
| Transfer or inspect configuration | Reuse the section navigation, detail rows and action hierarchy. Keep revision history readable at compact widths. |

Use the previous visual reviews alongside the [screen inventory](screen-inventory.md), [interaction states](interaction-states.md) and [resilience design handoff](resilience-testing.md).

## Verification

`make smoke-browser` exercises the redesigned shell through authentication, overview, services, scenarios, traffic, request inspection, configuration and settings. It checks 320 and 390 CSS pixel reflow, that all seven destinations and session controls fit, that the inspector precedes the traffic list on compact screens, and that an invalid code returns focus to the labelled field with its error. The onboarding and authoring journeys separately exercise keyboard interaction, validation, saved revisions and the U3 results contract at 1440 and 390 CSS pixels.

The compact shell measured 145 CSS pixels in Chrome at both checked widths. Sampled contrast ratios are 6.41:1 for muted text on the canvas, 7.55:1 for primary button text, 8.93:1 for navigation text on the rail, 3.66:1 for the input border on white and 5.73:1 for the focus outline on white. These measurements cover the shared tokens. Manual assistive-technology and touch-device checks remain open.

Set `STRESSWIRE_U4_SCREENSHOTS=dist/u4` when running the smoke suite to capture the synthetic console at 1440 and 390 CSS pixels.
