# The server's costs and income

A server can publish what it costs to run and what its supporters pay toward it. Its administrators choose how much to
publish, and many servers publish nothing. Nobody's own payments are ever shown, only totals.

## Where to find them

"Costs and income" opens from "Costs and funding" on the server's "About" page, where the server publishes its costs,
its income, or its funding meter. Anyone can read that page, signed in or not. Where the server shows its funding meter,
"Funding" in the menu leads there too, and on some servers a "Funding" section beside the timeline shows the meter on
wide screens.

Some people may read more: those whose role has the permission to read the server's finances, which a supporter plan can
give (see [Supporting your server](supporters.md#what-a-plan-gives)). For them, "Finance" in the navigation opens the
totals whatever the server publishes. Anyone else signed in who opens it reads "Only people allowed to read this
server's finances can see this page."

## This month's funding

The funding meter, "This month's funding", shows how much of this month's target the month's income covers so far, as a
percentage over "of November's costs covered", or "November is covered". The target is an amount the administrators set,
or "The target is this month's costs." Some servers show the amounts too ("¥12,000 of ¥20,000"); the share then counts
only the income in the target's currency, which the meter names, unless the server converts its totals to one currency:
then income in every currency counts, converted. "This month's costs include an estimate, so this may change." means part of the costs is not billed yet (see [Why recent figures change](#why-recent-figures-change)).

## Reading the totals

The table shows a row for each period, the latest first: "Costs", "Income", and "Balance", the income less the costs.
Some servers publish only the costs or only the income, and the page says which they do not publish; the balance is
shown only where both are.

- "Period" chooses "Week", "Month", or "Year". The table shows 8 weeks, 6 months, or 5 years at a time; "Earlier
  months" and "Later months" move the window. The period of today says "So far".
- "How payments count" chooses "Spread over their cycle" (the default), which splits a payment that covers more than a
  month by day over the time it covers, such as a yearly bill or a yearly subscription, to show what a month costs; or
  "In the period paid", which counts each payment on the day it was paid, as on a statement.
- "None" marks a period with no costs or no income.

The note under the table gives its rules: periods are calendar dates with no time zone, a week starts on Monday, and the
time zone in which each provider's bills and payments fall on their dates.

## Providers and categories

Where the server publishes the breakdown, the table under the totals, such as "November 2026 by provider", splits the
costs of the latest period shown by "Provider", the company paid (a cloud, a domain registrar), and by "Category":
"Servers", "Database", "Storage", "Network", "Domain", "Email", "Software", or "Other". "Total" sums them.

People who read the server's finances see the breakdown on every server, and on some servers also a table "… by item",
with the name or the administrators' note of each cost.

## Income from supporters

"Income" is what supporters paid through the server's payment provider, by subscribing to a plan or by tipping, less the
provider's fees. A refund is taken off in the period it was made. Who paid what is never shown.

Some servers also publish "Members by plan", how many people each plan has now, never what each pays. "The income
includes tips." under it means that tips are in the income too; how much of it they are is not shown.

## Why recent figures change

Costs a server imports from its cloud provider are estimates until the provider closes the month's bill, so the figures
of this month and the last can still change. "Estimate" marks them in the tables. A closed bill can still be corrected
later. Income appears once the server has read the payment back from the payment provider, and a later refund lowers the
income of the period it was made in.

## Currencies

Each currency is counted on its own: a period with costs in US dollars and in yen shows both, one under the other, and
the balance is figured in each currency apart. When the server has a base currency, the totals are also shown converted
to it, as an estimate, with the original amounts beside them; the rates used are on the page `/about/costs/rates`.
