# The campaign tracker

One workbook that the owner and the agents keep up to date: a sheet that lists the slices, and a sheet
for each slice with one row for each finding, from the finding to its closing evidence. It is the
report, and the only place where the rows live. Issues and chat link to it.

- Use the spreadsheet that the host can share, or an `.xlsx`. The formulas below take whole columns, so
  every spreadsheet reads them alike.
- Labels and values are in English, whatever language the conversation is in.
- A row is never deleted: its status changes. A finding outside the slice goes on the sheet of the
  slice that will touch it.
- A security finding follows "Security findings" in [SKILL.md](../SKILL.md): its row says nothing of
  the hole.

## Sheets, in order

1. **Slices**, below.
2. **S0 Setup**: one row for each step of "Before the first slice", in the columns of a slice sheet.
3. **S1 ...**, **S2 ...**: one for each slice, named by the state it moves (`S1 Checkout`).
4. **Contract map**: surface, number of contracts, folder. Under it, the code that no contract reaches,
   with the slice that reads it.
5. **Rules**: what the owner agreed to for this campaign, with dates.

## Slices sheet

Row 1 is the title. Rows 3 and 4 hold the headline, label over value:

| | A | B | C | D | E |
|---|---|---|---|---|---|
| 3 | Bugs fixed | Copies merged | Tests merged | Paths faster | Open items |
| 4 | `=SUM(H:H)` | `=SUM(I:I)` | `=SUM(J:J)` | `=SUM(L:L)` | `=SUM(F:F)-SUM(G:G)&" ("&SUM(K:K)&" Critical or High)"` |

The table of slices starts on row 7. Its numbers begin in column F, so the headline never adds itself
up, and a new slice is a new row with no headline to edit. `S1 …` stands for the name of the slice's
sheet.

| Column | Holds |
|---|---|
| A: # | `S0`, `S1`, … |
| B: Slice | The state it moves |
| C: Status | `To review`, `Reviewed`, `In progress`, `Done` |
| D: Note | What decides the slice: a prerequisite, a review it needs |
| E: Contracts covered | Every route, RPC, command or tool that the slice reads |
| F: Items | `=COUNTA('S1 …'!A:A)-1` |
| G: Closed | `=COUNTIF('S1 …'!D:D,"Done")+COUNTIF('S1 …'!D:D,"Left")` |
| H: Bugs fixed | `=COUNTIFS('S1 …'!B:B,"code",'S1 …'!C:C,"fix",'S1 …'!D:D,"Done")` |
| I: Copies merged | `=COUNTIFS('S1 …'!B:B,"code",'S1 …'!C:C,"merge",'S1 …'!D:D,"Done")` |
| J: Tests merged | `=COUNTIFS('S1 …'!B:B,"tests",'S1 …'!C:C,"merge",'S1 …'!D:D,"Done")+COUNTIFS('S1 …'!B:B,"tests",'S1 …'!C:C,"delete",'S1 …'!D:D,"Done")` |
| K: Open Critical and High | `=COUNTIFS('S1 …'!E:E,"Critical",'S1 …'!D:D,"<>Done",'S1 …'!D:D,"<>Left")+COUNTIFS('S1 …'!E:E,"High",'S1 …'!D:D,"<>Done",'S1 …'!D:D,"<>Left")` |
| L: Paths faster | `=COUNTIFS('S1 …'!C:C,"faster",'S1 …'!D:D,"Done")` |
| M: Read at | The commit of main that the reader read |

A slice is `Reviewed` when each contract in column E has been read with the eight questions. A contract
with no finding needs no row. A slice is `Done` when Items equals Closed.

## Slice sheets

One table, header in row 1.

| Column | Holds |
|---|---|
| A: ID | `1`, `2`, … within the slice, never reused |
| B: Kind | `setup`, `code`, `tests`: where the change lands |
| C: Verdict | `fix`, `merge`, `delete`, `faster`, `leave`; empty on a setup step |
| D: Status | `To do`, `Awaiting decision`, `Blocked`, `Issue open`, `In progress`, `PR open`, `Done`, `Left` |
| E: Urgency | `Critical`, `High`, `Medium`, `Low`; empty on `leave` and on a setup step |
| F: Finding | What is wrong or repeated, in the user's terms first, then the cause. The question, for `Awaiting decision`. The owner's decision, with its date. The reason, for `Left` |
| G: Evidence on main | A probe and its output, the test that fails, the search that finds no caller, the copies |
| H: Issue | A bug has one before its fix |
| I: PR | |
| J: Closing evidence | The merge commit, the test before and after, mutants killed of the total, the probes that the remaining tests caught, p50 and p90 against the baseline. `Done` needs it |
| K: Files | `path:line` of each copy, or of the code changed |

- A bug is `code` + `fix`. A gap in the tests with no bug behind it is `tests` + `fix`.
- A bug whose issue is open is still open. It closes as `Done` when it is fixed, or as `Left` when the
  owner decides not to fix it in this campaign.
- Sort by urgency, then by ID.

| ID | Kind | Verdict | Status | Urgency | Finding | Evidence on main | Issue | PR | Closing evidence | Files |
|---|---|---|---|---|---|---|---|---|---|---|
| 1 | code | fix | Done | Critical | A cancelled order stays in the list when it has two payments: the list drops repeats after filtering, the total counts every row | Probe on an empty database, twice: list `["b"]`, total 0 | #41 | #43 | `<sha>`, `<date>`. `orders.db.test` fails on main ×2, passes ×2 | `lib/orders.mjs:67`, `:203` |
| 2 | code | merge | Done | Medium | "The order can still be edited" is decided in 4 places | The 4 copies, and the input where one differs | #47 | #48 | `<sha>`. Mutants 19 of 19 killed | `mutations.mjs:57`, `:104` |
| 3 | tests | merge | Done | Low | One function is tested in two files, 8 tests each. One table now | The same cases in both | | #52 | `<sha>`. 8 probes, the table fails on each | `orders.test.mjs:17` |
| 4 | code | leave | Left | | Two `/customers` routes return the same: the frontend uses one for each source, over one implementation | `frontend/api.ts:161` | | | | `customers.mjs:245` |
