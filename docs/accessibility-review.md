# Console accessibility review

Evaluation target is WCAG 2.2 AA. This was a targeted source and interaction review of the existing design. It does not constitute a WCAG conformance audit. [WCAG 2.2](https://www.w3.org/TR/WCAG22/)

| Area | Finding or evidence |
| --- | --- |
| Focus and dialogs | Confirmations lacked an explicit focus restore path. The console now uses a shared native dialog hook that focuses through `showModal()` and restores the triggering control when it is still mounted. The browser test opens a confirmation, checks its initial focus, uses Escape, and checks focus return. |
| Chart description | The traffic chart had an accessible total with no time distribution. It now supplies 20-second bucket totals and a missing-evidence message through an accessible description. The visual chart is unchanged. |
| Keyboard and reflow | Navigation, visible focus, and modal Escape are exercised by the browser suite. Core routes and representative resilience views check desktop, intermediate, 390 px and practical 320 px layouts. Chromium also checks actual 200% browser zoom. The global main region has a skip link and receives navigation focus. The verification is scoped to the exercised views. |
| Status and data | Status badges use text as well as color. The console uses native controls and labels, table headers, alert and status regions, and a labelled persisted run status. The elapsed timer is outside the live status region. |
| Motion | The reviewed application stylesheet has no authored transitions or animation rules. Chart data and status update in place. |
| Contrast | Muted text on the canvas measured 6.41:1, and the focus outline on white measured 5.73:1. Regular chart fills measured 2.41:1 against white, below the 3:1 target for meaningful graphics. All bars now use the existing dark outline at 6.07:1 against white while retaining their fills. These are sampled pairs. [Earlier text contrast](checkpoint-d2-report.md#verification) |
| Remaining checks | A full keyboard-only walkthrough, native VoiceOver or other screen-reader announcements, physical touch-device checks, and a complete contrast sweep remain outstanding. Formal B3 beta acceptance remains a separate gate. |

The browser compatibility and screenshot evidence is tracked in the [platform report](platform-compatibility.md). Retain the approved visual design while following up on remaining interaction states.
