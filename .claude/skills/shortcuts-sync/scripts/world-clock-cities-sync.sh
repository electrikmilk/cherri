#!/usr/bin/env bash
# Compares the world clock cities Shortcuts knows with world_clock_cities.tsv: identifier, English
# name and country.
#
# Usage: world-clock-cities-sync.sh [--loctable PATH] [--city-db PATH]
#
# The ToolKit database only describes a city as the result of a query, so the cities come from
# AppSupport.framework instead:
# - Identifier and name: the English Localizable_Cities table, whose keys are the identifiers
#   Shortcuts writes for a city.
# - Country: CityInfo.db, the city's country_override when it has one (such as Kosovo), otherwise
#   the country_name of its locale, then the renames and corrections in derive_country below.
#   Cities with no country in the database (UTC, El-Aaiun, Gaza, Hebron, Ramallah, Vatican City)
#   keep just their name.
set -euo pipefail

resources="/System/Library/PrivateFrameworks/AppSupport.framework/Versions/A/Resources"
loctable="$resources/Localizable_Cities.loctable"
city_db="$resources/CityInfo.db"

while [ $# -gt 0 ]; do
	case "$1" in
	--loctable)
		loctable="$2"
		shift 2
		;;
	--city-db)
		city_db="$2"
		shift 2
		;;
	*)
		echo "Unknown option '$1'." >&2
		exit 2
		;;
	esac
done

for file in "$loctable" "$city_db"; do
	if [ ! -r "$file" ]; then
		echo "Not found: $file. Pass --loctable or --city-db to point at another." >&2
		exit 1
	fi
done

repo_root="$(git rev-parse --show-toplevel)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# The TSV stores composed (NFC) text, so a city typed in a file matches. The framework has some
# decomposed names, such as Côte d'Ivoire.
normalize() {
	perl -MUnicode::Normalize -CSD -pe '$_ = NFC($_)'
}

# Well known countries are abbreviated, names with a comma are shortened, and Nauru and San Marino
# are corrected because the database gives them the locale of another country.
derive_country() {
	awk -F'\t' -v OFS='\t' '
		$1 == "262" { $2 = "San Marino" }
		$1 == "503" { $2 = "Nauru" }
		$2 == "U.S.A." { $2 = "US" }
		$2 == "U.A.E." { $2 = "UAE" }
		$2 == "England" || $2 == "Scotland" || $2 == "Wales" { $2 = "UK" }
		$2 == "China mainland" || $2 == "Hong Kong SAR, China" || $2 == "Macao SAR, China" { $2 = "China" }
		$2 == "Saint Helena, Ascension and Tristan da Cunha" { $2 = "Saint Helena" }
		{ print }
	'
}

plutil -convert json -o - "$loctable" |
	jq -r '.en | to_entries[] | "\(.key)\t\(.value)"' |
	normalize |
	sort -n >"$work/names.tsv"

sqlite3 -readonly -separator $'\t' "$city_db" \
	"select c.identifier, coalesce(c.country_override, l.country_name, '')
	from cities c left join locales l on l.code = c.locale_code" |
	normalize |
	derive_country >"$work/countries.tsv"

sort -n "$repo_root/world_clock_cities.tsv" >"$work/cherri.tsv"

echo "macOS $(sw_vers -productVersion)"
echo "Shortcuts: $(wc -l <"$work/names.tsv" | tr -d ' ') cities, Cherri: $(wc -l <"$work/cherri.tsv" | tr -d ' ') cities"
echo

awk -F'\t' '
	FILENAME == ARGV[1] { country[$1] = $2; next }
	FILENAME == ARGV[2] { name[$1] = $2; next }
	{ cherri_name[$1] = $2; cherri_country[$1] = $3 }
	END {
		print "## In Shortcuts but missing from Cherri (TSV line to add)"
		for (id in name) if (!(id in cherri_name)) print id "\t" name[id] "\t" country[id]
		print ""
		print "## In Cherri but not in Shortcuts (identifier, name)"
		for (id in cherri_name) if (!(id in name)) print id "\t" cherri_name[id]
		print ""
		print "## Renamed (identifier, Cherri name, Shortcuts name)"
		for (id in cherri_name) if ((id in name) && cherri_name[id] != name[id]) print id "\t" cherri_name[id] "\t" name[id]
		print ""
		print "## Country differs (identifier, name, Cherri country, derived country)"
		for (id in cherri_name) if ((id in name) && cherri_country[id] != country[id]) print id "\t" cherri_name[id] "\t" cherri_country[id] "\t" country[id]
	}
' "$work/countries.tsv" "$work/names.tsv" "$work/cherri.tsv"
