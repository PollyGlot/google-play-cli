package exit

type Doc struct {
	Code      int
	Meaning   string
	RetrySafe string
}

func Catalog() []Doc {
	return []Doc{
		{0, "Success", "n/a"},
		{1, "Generic error (fallback when nothing more specific fits)", "no"},
		{2, "CLI misuse (unknown flag, bad value, repeated single-value flag, wrong number of positional args)", "no"},
		{3, "Safety flag required: well-formed, but a named --confirm/--grant-admin is missing; the message names it", "re-run with the named flag"},
		{4, "Denied by environment policy (GPLAY_READONLY): a mutating command was refused", "no; not resolvable by a flag, change the environment"},
		{10, "Authentication failure (SA invalid, token refused, scope missing, no developer-id)", "no"},
		{11, "Authorization (403: SA not invited on the app/account, or the API disabled in its Cloud project)", "no"},
		{20, "Client-side validation (malformed AAB, unknown locale, ...)", "no"},
		{30, "API 4xx other than auth/perms (not found, conflict, gone, ...), or a 2xx body gplay cannot decode", "no"},
		{40, "API 5xx (upstream temporarily unhealthy)", "yes"},
		{50, "Network (timeout, DNS, refused)", "yes"},
		{60, "State conflict (open edit, rate-limited, ambiguous target, ...)", "sometimes"},
		{70, "Findings present (a check command completed and reported drift, or `releases gate` halted a degraded release; NOT an error)", "no"},
		{71, "Insufficient data (a check command completed but had too little data to reach a verdict, and wrote nothing; NOT an error)", "no; re-run once more data is reported"},
	}
}
