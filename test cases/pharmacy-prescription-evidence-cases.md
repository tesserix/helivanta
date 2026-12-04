# Prescription evidence enforcement — PR #1895

Scope: new G/H/H1 counter quotes and sales, their retained image lifecycle,
recovery and invoice replay. Only synthetic fixtures; no real medicine supply,
patient data, licence authority or payments. `Available` means the private file
passed its scan, not that a clinical or regulatory decision was approved.

## Cases and verification boundary

| Case   | Scenario                                                            | Required outcome                                                                                           | Automated coverage                                                                                                        |
| ------ | ------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| RXE-01 | G, H and H1 cite a recorded prescription with no image              | Quote and posting return 409 `not_sellable`; stock and allowances stay unchanged                           | `TestPrescriptionSaleRequiresReleasedImageEvidence`, `TestPrescriptionEvidenceMustBeCleanAndBelongToTheCitedPrescription` |
| RXE-02 | Another prescription has a clean image; cited prescription has none | Other evidence grants nothing                                                                              | Same lifecycle test, each class                                                                                           |
| RXE-03 | Exact image is upload-pending                                       | Both operations refuse without consumption                                                                 | Same lifecycle test, each class                                                                                           |
| RXE-04 | Exact image is scan-pending                                         | Both operations refuse without consumption                                                                 | Same lifecycle test, each class                                                                                           |
| RXE-05 | Scanner rejects the image                                           | Both operations refuse without consumption                                                                 | Same lifecycle test, each class                                                                                           |
| RXE-06 | Scanner is unavailable                                              | Both operations refuse; retry uses the next retained scan attempt                                          | Same lifecycle test, each class                                                                                           |
| RXE-07 | Exact image becomes available through the owner processor           | Quote succeeds; posting consumes stock once                                                                | Same lifecycle test, each class                                                                                           |
| RXE-08 | Retry a successful prescription sale with the same ID and payload   | Identical retained receipt, no duplicate stock consumption                                                 | Same lifecycle test; `TestASplitAllocationIsOneDispensingAndAReplayIsNone`                                                |
| RXE-09 | Insert a prescription sale line directly without clean evidence     | Database guard refuses, independent of HTTP handler                                                        | `TestDatabaseRefusesPrescriptionSaleWithoutReleasedEvidence`                                                              |
| RXE-10 | Quote refusal in the counter UI                                     | Basket retained; no payment/post action until a valid quote; scoped image-management link opens separately | Counter regression `retains a prescription basket and offers scoped evidence recovery before retrying its quote`          |
| RXE-11 | Correct image evidence, return and retry pricing                    | Same basket payload is re-quoted; payment becomes available; recovery itself posts no sale                 | Same counter regression                                                                                                   |
| RXE-12 | OTC basket                                                          | No image-management prerequisite; normal quote, cash and invoice behavior                                  | Existing OTC counter regression, including absence of the recovery link                                                   |
| RXE-13 | Missing sale permission or another tenant's retained invoice        | Server refuses unauthorized operation/disclosure                                                           | `TestASalePricesAtBatchMRPEarliestExpiryFirst`                                                                            |
| RXE-14 | Two tills or split batches use a prescription                       | Existing quantity/dispensing limits remain enforced                                                        | `TestTwoTillsCannotOverDispenseOnePrescription`, `TestASplitAllocationIsOneDispensingAndAReplayIsNone`                    |

## Evidence recorded for this change

The counter recovery regression was observed failing for the absent link before
implementation, then passing. The affected counter, prescription and licence
component suite passed all 50 tests. These tests isolate the API; they do not
prove a deployed integration or scan worker.

The expanded Go database tests compile and vet passes. Their execution, direct
SQL enforcement and migration application require the real database CI harness;
they are not marked passed by compilation. The supported CI runtime must also
pass the protected checks for the exact pushed head.

## Production acceptance still required

1. Complete the independent two-person licence journey #1391 through normal
   accounts and private evidence flows. An automated pair of test identities is
   not a substitute for that live gate.
2. After the reviewed merge/release and explicit migration approval, execute the
   evidence refusals and clean acceptance in the authorized synthetic workspace.
   A general feature-unavailable response is not evidence of image enforcement.
3. Verify outlet and tenant isolation using separately authorized resources,
   retained historical invoices created before enforcement, their unchanged
   replay, and unaffected OTC behavior. New-sale replay tests do not alone prove
   pre-enforcement history compatibility.
4. Record the exact deployed revision, request outcomes and attributable audit
   evidence without passwords, tokens, private file bytes or real patient data.

Keep #1467 open until these deployment-specific results exist. Migration 0079 is
forward-only; an application-image rollback leaves its database guard active.
