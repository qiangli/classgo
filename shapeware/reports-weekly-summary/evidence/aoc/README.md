# Weekly summary approval and undo

Two fresh offline Linux containers ran the S3 preview with synthetic fixtures.
ClassGo sprint tip `b275730` supplied the surface. Harness revision `c718bd6`
used Bashy `345f01d0e1742f9fce8c7bc9ba63d95331409231`.

| Run | Result (assertions) | Shared before approval and after undo | Verified preview and shared after approval | Refused stale candidate |
|---|---|---|---|---|
| 1 | PASS (71) | `898cad47f1951d474d6d258a4f5b4c9abd2b047d` | `e875505ee54a863009bdb17096bdf292ec024c1b` | `ebbd5a9b08f2adfb9662dfbf366e3edb3a29b2f4` |
| 2 | PASS (71) | `b4b1e5b578020bcb391b3369ed53d5d0d2d1f658` | `6cf6e320f8923bedbd35cf70feee1f15780d51c4` | `ffb87ebf133f248e7274c1d57d7079ec83d1e509` |

| Run | Shared baseline | Mounted candidate | Shared after approval | Shared after undo |
|---|---|---|---|---|
| 1 | [Before](run1-before.png) | [Preview](run1-preview.png) | [Approved](run1-after.png) | [Restored](run1-undo.png) |
| 2 | [Before](run2-before.png) | [Preview](run2-preview.png) | [Approved](run2-after.png) | [Restored](run2-undo.png) |

In both runs the account member filed “show the date range above the totals.”
The queue retained the reason and expected result in the wish text. Filing it
created no work directory, candidate revision or verification evidence.

The owner reviewed three fixture expectations and granted the contractor scope
for the offline venue. Both isolated candidates passed the installed checks.
The contractor opened the verified preview and received an owner-tier refusal
when attempting approval. The shared page still served the baseline.

After the owner approved the verified revision, the shared browser showed
**2026-02-09 to 2026-02-15** above the same seven totals. The stale approval
refusal named the original baseline and the newly active revision in each run.

**Undo required withdrawing the reviewed spec change.** With the new expectations
installed, the restore gate refused the baseline. The owner restored the three
original expectations and retried undo. The served revision and screenshot
then matched the pre-approval baseline exactly. Each final ledger retained all
three attempts: member wish pending, approved candidate undone, stale candidate
failed.
