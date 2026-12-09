# The server's costs and income

A server can publish what it costs to run and what its supporters pay toward it. Its administrators choose how much to
publish, and many servers publish nothing. Nobody's own payments are ever shown, only totals.

## Where to find them

"Costs and income" opens from "Costs and funding" on the server's "About" page, where the server publishes its costs,
its income, or its funding meter. Anyone can read that page, signed in or not. Where the server shows its funding meter,
"Funding" in the menu leads there too, and on some servers a "Funding" section beside the timeline shows the meter on
wide screens.

Some people may read more: those whose role has the permission to read the server's finances, which a supporter plan can
give (see [Supporting your server](supporters.md#what-a-plan-gives)). For them, "Server finances" in the navigation opens the
same month page with everything on it, whatever the server publishes. Anyone else signed in who opens it reads "Only
people allowed to read this server's finances can see this page."

## This month's funding

The funding meter, "This month's funding", shows how much of this month's target the month's income reaches so far, as
a percentage, and under it what the target is: "of the ¥20,000 monthly goal", an amount the administrators set, or
"of November's costs covered, counted in JPY" ("November is covered, counted in JPY" once it is). A server that shows
the percentage alone does not say which, and the meter reads "of November's funding target". Where the server shows
the amounts, the page "Costs and income" says them in that line ("¥12,000 of the ¥20,000 monthly goal"). Only the income in the target's currency counts, unless the server converts its
totals to one currency: then income in every currency counts, converted. "This month's costs include an estimate, so
this may change." means part of the costs is not billed yet (see
[Why recent figures change](#why-recent-figures-change)).

## Reading a month

The page shows one month, this month at first ("So far"). The arrows beside the month, the month itself (a list of
every month), and the list "Every month" open another, and the address keeps it, so a month can be linked. The month reads as one statement: "Income", then the
costs by category ("Servers", "Database", "Storage", "Network", "Domain", "Email", "Software", "Other") with each
provider, the company paid, under its category where the server publishes the breakdown, then "Total costs" and
"Balance", the income less the costs. Some servers publish only the costs or only the income, and the page says which
they do not publish; the balance is shown only where both are. People who read the server's finances also see the
month's items, with the name or the administrators' note of each cost on some servers.

A payment that covers more than a month, such as a yearly bill or a yearly subscription, is split by day over the time
it covers, to show what a month costs. "How these numbers are counted" gives the other rules: months are calendar months
with no time zone, and each provider's bills and payments fall on their dates in its time zone.

"Every month" lists the months under each year, the year's total first; a month opens its statement.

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

Each currency is counted on its own: a month with costs in US dollars and in yen shows both, one under the other, and
each currency has its own balance. When the server has a base currency, the amounts are also shown converted to it,
marked "≈" as an estimate, with the original amounts under them in the month's statement; the rates used are on the
page `/about/costs/rates`.
