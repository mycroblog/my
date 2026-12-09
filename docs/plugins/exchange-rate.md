<!-- Code generated from api/plugin by "scripts/task.sh api:plugin-generate". DO NOT EDIT. -->

# Exchange rate protocol

The services, messages, and enums of the package `my.plugin.exchange_rate.v1`, which [`exchange_rate.proto`](../../api/plugin/my/plugin/exchange_rate/v1/exchange_rate.proto) defines.

The exchange rates that convert the costs and the income of the server to its base currency. A plugin names the
provider of its rates, which the server shows next to them.

## Services

### `ExchangeRateService`

#### `GetRates`

```proto
rpc GetRates(GetRatesRequest) returns (GetRatesResponse);
```

Request: [`GetRatesRequest`](#getratesrequest). Response: [`GetRatesResponse`](#getratesresponse).

GetRates returns the current rate of each currency to the base currency. The server calls it at start and after the
UTC date changes, until it has the rates of the day, and records each rate as the rate of that UTC date: it does not
ask again for a currency whose rate of the day it has. A failed call, a transport error included, is retried later,
so the same call may come twice. It lasts plugin_exchange_rate_timeout at most.

## Messages

### `GetRatesRequest`

- `base_currency` (`string`, field 1): The ISO 4217 code of the currency the rates convert to.
- `currencies` (repeated `string`, field 2): The ISO 4217 codes of the currencies that the costs and the income of the server use, other than the base currency,
  in alphabetical order, at least one.

### `GetRatesResponse`

- `rates` (repeated [`Rate`](#rate), field 1): At most one rate per currency of the request. A currency that the provider has no rate of gets none, and the call
  still succeeds: the server asks for it again the next UTC day. The server skips a rate of a currency it did not ask
  for, a second rate of a currency, and a rate whose value or date is not valid.
- `provider_name` (`string`, field 2): The name of the provider of the rates, such as "European Central Bank", at most 100 characters on one line. A
  response without it is a failure that records no rate.
- `provider_url` (`string`, field 3): A page of the provider about its rates, which the server links next to them. The server keeps only an https URL and
  never fetches it; it drops any other URL and keeps the name.

### `Rate`

The rate of one currency.

- `currency` (`string`, field 1): The ISO 4217 code of the currency: one of the request.
- `rate` (`string`, field 2): How many units of the base currency one unit of the currency is worth, as a decimal above zero with at most 12
  digits before the point and 12 after it, such as "151.37" or "0.0066": no sign, exponent, or grouping.
- `as_of` (`string`, field 3): The date of the provider's rate, YYYY-MM-DD, which may be before the day of the call, such as the last business day.
