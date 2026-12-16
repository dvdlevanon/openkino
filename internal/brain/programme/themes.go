package programme

import (
	"regexp"
	"slices"
	"strings"
)

// Text is a wording by interface language ("en", "he").
type Text map[string]string

// In is the text in a language, else in English.
func (t Text) In(lang string) string {
	if s := t[lang]; s != "" {
		return s
	}
	return t["en"]
}

// group is what a theme is about. Rows on at the same time differ: a group
// has at most its limit of them.
type group string

const (
	byStory  group = "story"  // what happens in it
	byMood   group = "mood"   // how it feels
	byEra    group = "era"    // when it was made
	byLength group = "length" // how long it takes
	byPraise group = "praise" // what others said of it
	byPerson group = "person" // one director or actor
	forAll   group = "family" // with children around
	inParts  group = "series" // series
	trueLife group = "true"   // documentaries and history
)

var limits = map[group]int{byStory: 2, byMood: 2, byEra: 1, byLength: 1, byPraise: 1, byPerson: 1, forAll: 1, inParts: 1, trueLife: 1}

// span is days of the year, from and to as month*100+day; a span may run
// over the new year.
type span struct{ from, to int }

func (s span) has(day int) bool {
	if s.from <= s.to {
		return day >= s.from && day <= s.to
	}
	return day >= s.from || day <= s.to
}

// shelf is which titles a theme draws from before its own rule.
type shelf int

const (
	films  shelf = iota // feature films for grown-ups, no documentaries
	family              // films with the family or animation genre
	docs                // documentary films
	series              // series
	shorts              // films under shortFilm minutes
)

// theme is a row the editor can put on: its words and which titles fit.
type theme struct {
	id    string
	group group
	from  shelf
	fits  func(*Title) bool
	// season limits the theme to a time of the year, when it goes first.
	season *span
	famous bool // its films may all be famous
	name   Text
	line   Text
}

// about is what a theme is of, for its rest: a person's theme is of the
// person, directing or acting.
func (t theme) about() string {
	if _, person, ok := strings.Cut(t.id, ":"); ok {
		return person
	}
	return t.id
}

func tx(en, he string) Text { return Text{"en": en, "he": he} }

// The rules themes are made of.
type rule = func(*Title) bool

func all(rs ...rule) rule {
	return func(t *Title) bool {
		return !slices.ContainsFunc(rs, func(r rule) bool { return !r(t) })
	}
}

func anyOf(rs ...rule) rule {
	return func(t *Title) bool {
		return slices.ContainsFunc(rs, func(r rule) bool { return r(t) })
	}
}

func not(r rule) rule { return func(t *Title) bool { return !r(t) } }

// genre is a title in any of the genres.
func genre(ids ...string) rule {
	return func(t *Title) bool {
		return slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(t.Genres, id) })
	}
}

func years(from, to int) rule {
	return func(t *Title) bool { return t.Year >= from && t.Year <= to }
}

func minutes(from, to int) rule {
	return func(t *Title) bool { return t.Minutes >= from && t.Minutes <= to }
}

// onList is a title on any of the outside lists.
func onList(ids ...string) rule {
	return func(t *Title) bool {
		return slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(t.Lists, id) })
	}
}

// about is a title whose English overview has any of the words.
func about(words string) rule {
	re := regexp.MustCompile(`(?i)\b(?:` + words + `)\b`)
	return func(t *Title) bool { return re.MatchString(t.Overview) }
}

// score is a title rated at least so; one with no rating passes, as a row
// takes few of them.
func score(least float64) rule {
	return func(t *Title) bool { return !t.Rated || t.Score >= least }
}

func fame(least, most float64) rule {
	return func(t *Title) bool { return t.Rated && t.Fame >= least && t.Fame <= most }
}

func anything(*Title) bool { return true }

// themes are the written themes; the people's are made from the library.
var themes = []theme{
	// What happens in it.
	{id: "heist", group: byStory, fits: all(genre("crime", "thriller", "comedy", "action"), about(`heists?|robbery|robberies|robbers?|rob|bank robbers?|thieves|thief|steal|stealing|safecracker|burglars?|burglary`)),
		name: tx("The perfect plan", "התוכנית המושלמת"), line: tx("Heists, and what goes wrong with them.", "שוד מתוכנן לפרטים, ומה שמשתבש בדרך.")},
	{id: "courtroom", group: byStory, fits: all(genre("drama", "crime"), about(`lawyers?|attorneys?|on trial|jury|courtroom|prosecutor|defen[cs]e counsel`)),
		name: tx("All rise", "כולם לקום"), line: tx("Lawyers, juries and one hard question.", "עורכי דין, מושבעים ושאלה אחת קשה.")},
	{id: "prison", group: byStory, fits: about(`in prison|prison (?:guard|warden|break|escape|sentence)|inmates?|convicts?|penitentiary|death row|alcatraz|incarcerated`),
		name: tx("Behind bars", "מאחורי סורג ובריח"), line: tx("Getting in is easy.", "להיכנס זה החלק הקל.")},
	{id: "spies", group: byStory, fits: about(`spy|spies|espionage|secret agents?|cia (?:agent|officer|operative)|mi6|kgb|mossad|double agent|intelligence (?:officer|agent|agency)`),
		name: tx("Trust no one", "אל תסמכו על אף אחד"), line: tx("Spies, secrets and the wrong briefcase.", "מרגלים, סודות והמזוודה הלא נכונה.")},
	{id: "detective", group: byStory, fits: all(genre("crime", "mystery", "thriller"), about(`detectives?|private eye|private investigator|inspector|sleuth|investigates?|investigating|investigation`)),
		name: tx("Who did it?", "אז מי עשה את זה?"), line: tx("A body, a detective, and everybody lies.", "גופה, בלש, וכולם משקרים.")},
	{id: "mob", group: byStory, fits: all(genre("crime", "drama", "thriller"), about(`mafia|mob|mobsters?|gangsters?|godfather|crime boss|crime family|cartel|drug lord|underworld`)),
		name: tx("It's only business", "זה רק עסקים"), line: tx("Families you would not marry into.", "משפחות שלא כדאי להתחתן לתוכן.")},
	{id: "sport", group: byStory, fits: about(`boxer|boxing|football (?:team|coach|player)|baseball|basketball|hockey|racing driver|race car|olympic|wrestler|soccer`),
		name: tx("The last round", "הסיבוב האחרון"), line: tx("You don't have to like sport.", "לא חייבים לאהוב ספורט.")},
	{id: "music-life", group: byStory, fits: anyOf(genre("music"), about(`musicians?|singer|rock band|jazz|pianist|composer|orchestra`)),
		name: tx("Turn it up", "תגבירו"), line: tx("Films that sound as good as they look.", "סרטים שנשמעים טוב לפחות כמו שהם נראים.")},
	{id: "journalists", group: byStory, fits: about(`journalists?|reporters?|newspaper|newsroom|news anchor|television news|editor|correspondent`),
		name: tx("Stop the press", "עצרו את הדפוס"), line: tx("Somebody asked one question too many.", "מישהו שאל שאלה אחת יותר מדי.")},
	{id: "revenge", group: byStory, fits: about(`revenge|vengeance|avenge|avenging|vendetta|retribution|get even`),
		name: tx("A cold dish", "מנה שמגישים קרה"), line: tx("They should have left them alone.", "היו צריכים פשוט להניח להם.")},
	{id: "con", group: byStory, fits: about(`con man|con men|con artists?|swindlers?|hustlers?|impostor|imposter|scam|poses as|posing as|pretends to be|pretending to be|false identity|mistaken for`),
		name: tx("Not who they say", "לא מי שהם אומרים"), line: tx("Liars, hustlers and very good actors.", "שקרנים, נוכלים ושחקנים טובים מאוד.")},
	{id: "hitman", group: byStory, fits: about(`hit ?man|hit ?men|assassins?|contract killer|hired killer|gun for hire|bounty hunters?`),
		name: tx("Nothing personal", "שום דבר אישי"), line: tx("Professionals on a bad day at work.", "אנשי מקצוע ביום רע במיוחד.")},
	{id: "at-sea", group: byStory, fits: about(`submarines?|sailors?|shipwreck\w*|pirates?|at sea|yacht|ocean liner`),
		name: tx("Deep water", "מים עמוקים"), line: tx("Ships, submarines and no way off.", "ספינות, צוללות, ואין לאן לרדת.")},
	{id: "space", group: byStory, fits: all(genre("science-fiction", "adventure", "drama"), about(`space|astronauts?|planets?|alien|aliens|mars|galaxy|spaceship|spacecraft|nasa|extraterrestrials?`)),
		name: tx("Far from home", "רחוק מהבית"), line: tx("Space is big, and help is late.", "החלל גדול, והעזרה מאחרת.")},
	{id: "future", group: byStory, fits: all(genre("science-fiction"), about(`future|robots?|androids?|cyborg|artificial|virtual|computer|dystopian|post-apocalyptic|time travel|scientists?|experiment|clone`)),
		name: tx("Tomorrow, unfortunately", "המחר, לצערנו"), line: tx("The future as the past was afraid of it.", "העתיד, כמו שחששו ממנו פעם.")},
	{id: "road", group: byStory, fits: about(`road trip|on the road|cross-country|hitchhik\w+|journey across|travels? across|drives? across|drifters?|on the run|fugitives?`),
		name: tx("Just drive", "פשוט לנסוע"), line: tx("It's never about where they're going.", "זה אף פעם לא באמת על היעד.")},
	{id: "marriage", group: byStory, fits: all(genre("drama", "comedy", "romance"), about(`marriage|married couple|husband and wife|divorce|divorced|affair|infidelity|wedding|newlyweds?|fianc[eé]e?`)),
		name: tx("For better, for worse", "בטוב וברע"), line: tx("Couples. Watch it together, carefully.", "זוגות. לראות ביחד, בזהירות.")},
	{id: "teachers", group: byStory, fits: all(not(genre("horror")), about(`teachers?|high school|boarding school|classroom|college (?:student|professor)s?`)),
		name: tx("Back to school", "בחזרה לספסל הלימודים"), line: tx("One teacher, one class, one year that changes things.", "מורה, כיתה, ושנה אחת שמשנה הכול.")},
	{id: "power", group: byStory, fits: all(genre("drama", "history"), about(`president|prime minister|politicians?|senator|election|white house|queen|throne|monarch`)),
		name: tx("The corridors of power", "במסדרונות השלטון"), line: tx("People who want the big chair.", "אנשים שרוצים את הכיסא הגדול.")},
	{id: "new-york", group: byStory, fits: about(`new york(?: city)?|manhattan|brooklyn|harlem|bronx|wall street`),
		name: tx("New York stories", "סיפורים מניו יורק"), line: tx("The city plays itself.", "והעיר משחקת את עצמה.")},
	{id: "europe", group: byStory, fits: all(not(genre("war", "horror", "action")), about(`paris|rome|venice|italy|florence|tuscany|barcelona|madrid|lisbon|vienna|greek island|french village`)),
		name: tx("A ticket to Europe", "כרטיס לאירופה"), line: tx("Paris, Rome, London, and no airport.", "פריז, רומא, לונדון, בלי שדה תעופה.")},
	{id: "survive", group: byStory, fits: all(not(genre("comedy")), about(`survival|stranded|wilderness|avalanche|desert island|jungle|against the elements|plane crash`)),
		name: tx("Stay alive", "להישאר בחיים"), line: tx("Best seen under a blanket.", "הכי טוב מתחת לשמיכה.")},
	{id: "small-town", group: byStory, fits: all(not(genre("war", "western", "action")), about(`small town|small-town|village|rural`)),
		name: tx("A quiet little town", "עיירה קטנה ושקטה"), line: tx("It only looks that way from the road.", "ככה זה נראה רק מהכביש.")},

	// How it feels.
	{id: "nail-biters", group: byMood, fits: all(genre("thriller"), score(6.8)),
		name: tx("Hold your breath", "לעצור את הנשימה"), line: tx("Good thrillers. Phones away.", "מותחנים טובים. את הטלפון שמים בצד.")},
	{id: "laugh", group: byMood, fits: all(genre("comedy"), not(genre("drama", "thriller", "war", "horror")), score(6.2)),
		name: tx("Just to laugh", "פשוט לצחוק"), line: tx("Nothing to understand, nothing to discuss.", "אין מה להבין ואין מה לנתח.")},
	{id: "bittersweet", group: byMood, fits: all(genre("comedy"), genre("drama"), score(6.6)),
		name: tx("Funny, and then not", "מצחיק, ואז פחות"), line: tx("Comedies with a lump in the throat.", "קומדיות שמשאירות גוש בגרון.")},
	{id: "romance", group: byMood, fits: all(genre("romance"), not(genre("war", "horror")), score(6.5)),
		name: tx("Two people meet", "שני אנשים נפגשים"), line: tx("Love stories that earn it.", "סיפורי אהבה שמרוויחים את זה ביושר.")},
	{id: "date", group: byMood, fits: all(genre("romance"), genre("comedy"), score(6.0)),
		name: tx("A light evening for two", "ערב קליל לשניים"), line: tx("Romantic comedies, no homework.", "קומדיות רומנטיות, בלי שיעורי בית.")},
	{id: "action", group: byMood, fits: all(genre("action"), not(genre("war", "western")), score(6.3)),
		name: tx("Things blow up", "דברים מתפוצצים"), line: tx("Loud, fast and very sure of itself.", "רועש, מהיר ובטוח בעצמו.")},
	{id: "adventure", group: byMood, fits: all(genre("adventure"), not(genre("war")), score(6.4)),
		name: tx("The long way round", "בדרך הארוכה"), line: tx("Maps, deserts and one bad idea.", "מפות, מדבריות ורעיון אחד גרוע.")},
	{id: "western", group: byMood, fits: genre("western"),
		name: tx("High noon", "צהרי היום"), line: tx("Dust, hats and few words.", "אבק, כובעים ומעט מילים.")},
	{id: "war", group: byMood, fits: all(genre("war"), score(6.3)),
		name: tx("At war", "אנשים במלחמה"), line: tx("Not easy, and worth it.", "לא קל, ושווה את זה.")},
	{id: "heavy", group: byMood, fits: all(genre("drama"), not(genre("comedy", "action", "adventure", "war")), score(7.2)),
		name: tx("When you have the strength", "כשיש כוח"), line: tx("Big dramas, for an evening when you're awake.", "דרמות גדולות, לערב שבו אתם ערניים.")},
	{id: "fantasy", group: byMood, fits: genre("fantasy"),
		name: tx("Not of this world", "לא מהעולם הזה"), line: tx("Magic, curses and the odd ghost.", "קסמים, קללות ורוח רפאים פה ושם.")},
	{id: "mystery", group: byMood, fits: all(genre("mystery"), score(6.3)),
		name: tx("Something is off", "משהו פה לא בסדר"), line: tx("You will want to watch the end twice.", "את הסוף תרצו לראות פעמיים.")},
	{id: "gangster-comedy", group: byMood, fits: all(genre("crime"), genre("comedy")),
		name: tx("Crime doesn't pay, but it's funny", "הפשע לא משתלם, אבל מצחיק"), line: tx("Bad people being bad at it.", "אנשים רעים שגם לא טובים בזה.")},
	{id: "two-cops", group: byMood, fits: all(genre("action"), genre("crime"), about(`new partner|his partner|partnered|teams? up|paired with`)),
		name: tx("Bad cop, worse cop", "שוטר רע, שוטר יותר רע"), line: tx("Partners who can't stand each other.", "שותפים שלא סובלים זה את זה.")},

	// When it was made.
	{id: "black-white", group: byEra, fits: all(years(1930, 1949), score(6.6)),
		name: tx("Before colour", "לפני הצבע"), line: tx("Give them ten minutes and you won't leave.", "תנו להם עשר דקות, ולא תקומו.")},
	{id: "fifties", group: byEra, fits: all(years(1950, 1959), score(6.5)),
		name: tx("Golden Hollywood", "הוליווד של הזהב"), line: tx("The fifties: suits, smoke and sharp talk.", "שנות החמישים: חליפות, עשן ושיחות שנונות.")},
	{id: "sixties", group: byEra, fits: all(years(1960, 1969), score(6.5)),
		name: tx("The sixties", "שנות השישים"), line: tx("When everybody looked better.", "כשכולם נראו טוב יותר.")},
	{id: "seventies", group: byEra, fits: all(years(1970, 1979), score(6.7)),
		name: tx("The nervous seventies", "שנות השבעים העצבניות"), line: tx("The decade nobody trusted anybody.", "העשור שבו איש לא סמך על איש.")},
	{id: "eighties", group: byEra, fits: all(years(1980, 1989), score(6.5)),
		name: tx("The video shop, 1988", "ספריית הווידאו, 1988"), line: tx("Please rewind.", "נא להחזיר לאחר גלגול לאחור.")},
	{id: "nineties", group: byEra, fits: all(years(1990, 1999), score(7.0)),
		name: tx("The nineties were good", "שנות התשעים היו טובות"), line: tx("You have seen half. This is the other half.", "חצי כבר ראיתם. זה החצי השני.")},
	{id: "two-thousands", group: byEra, fits: all(years(2000, 2009), score(6.9)),
		name: tx("Twenty years ago, already", "כבר עברו עשרים שנה"), line: tx("The best of the two-thousands.", "הטובים של שנות האלפיים.")},
	{id: "lately", group: byEra, fits: all(years(2015, 2100), score(6.5)),
		name: tx("From recent years", "מהשנים האחרונות"), line: tx("The ones you meant to get to.", "אלה שהתכוונתם להגיע אליהם.")},

	// How long it takes.
	{id: "under-95", group: byLength, fits: all(minutes(60, 94), score(6.4)),
		name: tx("Done by ten", "נגמר עד עשר"), line: tx("Good films under 95 minutes.", "סרטים טובים, פחות מ־95 דקות.")},
	{id: "short-funny", group: byLength, fits: all(genre("comedy"), minutes(60, 99), score(6.0)),
		name: tx("Short and funny", "קצר ומצחיק"), line: tx("For a tired evening.", "לערב עייף.")},
	{id: "short-tense", group: byLength, fits: all(genre("thriller", "crime", "mystery"), minutes(60, 104), score(6.3)),
		name: tx("Short and tense", "קצר ומותח"), line: tx("In, out, no extra scenes.", "נכנסים, יוצאים, בלי סצנות מיותרות.")},
	{id: "epic", group: byLength, fits: all(minutes(150, 400), score(7.0)),
		name: tx("One long evening", "ערב אחד ארוך"), line: tx("Two and a half hours and up. Start early.", "שעתיים וחצי ומעלה. כדאי להתחיל מוקדם.")},

	// What others said of it.
	{id: "oscar", group: byPraise, fits: onList("oscar-best-picture"),
		name: tx("And the Oscar goes to", "והאוסקר הולך אל"), line: tx("Best Picture winners. You be the judge.", "זוכי הסרט הטוב ביותר. עכשיו תורכם לשפוט.")},
	{id: "oscar-season", group: byPraise, season: &span{215, 320}, fits: onList("oscar-best-picture", "oscar-nominees"),
		name: tx("Oscar season", "עונת האוסקר"), line: tx("Winners, and some who should have been.", "זוכים, וכמה שהיו צריכים לזכות.")},
	{id: "robbed", group: byPraise, fits: all(onList("oscar-nominees"), not(onList("oscar-best-picture")), score(7.0)),
		name: tx("Robbed", "נשדדו"), line: tx("Nominated for Best Picture, went home with nothing.", "היו מועמדים לסרט הטוב ביותר, וחזרו הביתה בלי.")},
	{id: "best-ever", group: byPraise, famous: true, fits: onList("imdb-top-250"),
		name: tx("The ones everybody means", "אלה שכולם מתכוונים אליהם"), line: tx("From the 250 highest rated films ever.", "מתוך 250 הסרטים עם הדירוג הגבוה בכל הזמנים.")},
	{id: "hidden", group: byPraise, fits: all(score(6.9), fame(0, 0.8)),
		name: tx("Nobody told you", "אף אחד לא סיפר לכם"), line: tx("Very good films that few have seen.", "סרטים טובים מאוד שמעטים ראו.")},
	{id: "festival", group: byPraise, fits: onList("palme-dor", "golden-lion", "golden-bear", "oscar-international", "criterion"),
		name: tx("For the curious", "לסקרנים"), line: tx("Festival winners and films people write books about.", "זוכי פסטיבלים, וסרטים שכתבו עליהם ספרים.")},
	{id: "crowd", group: byPraise, famous: true, fits: all(fame(0.85, 9), score(6.8)),
		name: tx("How have you not seen it?", "איך עוד לא ראיתם?"), line: tx("The whole world has. No one will know.", "כל העולם כבר ראה. אף אחד לא יגלה.")},

	// With children around.
	{id: "family-night", group: forAll, from: family, fits: all(minutes(70, 400), score(6.5)),
		name: tx("Everyone on the sofa", "כולם לספה"), line: tx("For children, and not a punishment for parents.", "לילדים, ולא עונש להורים.")},
	{id: "animation", group: forAll, from: family, fits: all(genre("animation"), minutes(60, 400), score(6.9)),
		name: tx("Drawn, not childish", "מצויר, לא ילדותי"), line: tx("Animation that grown-ups finish too.", "אנימציה שגם מבוגרים נשארים עד הסוף.")},
	{id: "family-old", group: forAll, from: family, fits: all(years(1930, 1995), minutes(60, 400), score(6.3)),
		name: tx("What you watched as children", "מה שראיתם בתור ילדים"), line: tx("Now show it to someone.", "עכשיו תראו את זה למישהו.")},
	{id: "family-live", group: forAll, from: family, fits: all(not(genre("animation")), minutes(60, 400), score(6.0)),
		name: tx("Saturday morning", "שבת בבוקר"), line: tx("Adventures with no cartoon in sight.", "הרפתקאות עם אנשים אמיתיים.")},
	{id: "shorts", group: forAll, from: shorts, fits: anything,
		name: tx("Five more minutes", "עוד חמש דקות"), line: tx("Tiny films before bed.", "סרטים קטנטנים לפני השינה.")},

	// Series.
	{id: "series-any", group: inParts, from: series, fits: anything,
		name: tx("A series to move into", "סדרה לעבור לגור בה"), line: tx("One more episode, every time.", "עוד פרק אחד, כל פעם מחדש.")},
	{id: "series-docs", group: inParts, from: series, fits: genre("documentary", "war-politics"),
		name: tx("History, in episodes", "היסטוריה, בפרקים"), line: tx("An hour each, and you come out knowing something.", "שעה לפרק, ויוצאים עם משהו.")},

	// It happened.
	{id: "true-story", group: trueLife, fits: anyOf(all(genre("history"), score(6.5)), about(`true story|real-life|true events|based on the life|true-life|biography|biopic`)),
		name: tx("It really happened", "זה קרה באמת"), line: tx("Mostly.", "פחות או יותר.")},
	{id: "docs", group: trueLife, from: docs, fits: minutes(40, 400),
		name: tx("No actors", "בלי שחקנים"), line: tx("Documentaries stranger than the films.", "סרטים תיעודיים מוזרים יותר מהעלילתיים.")},
	{id: "ww2", group: trueLife, fits: all(genre("war", "history"), about(`world war ii|world war 2|wwii|second world war|nazis?|holocaust|hitler|d-day|concentration camp`)),
		name: tx("1939 to 1945", "מ־1939 עד 1945"), line: tx("The stories that war is still telling.", "הסיפורים שהמלחמה ההיא עדיין מספרת.")},
	{id: "ancient", group: trueLife, fits: all(genre("history", "war", "adventure"), about(`roman empire|ancient|medieval|knights?|crusades?|gladiator|emperor|samurai|vikings?|king arthur`)),
		name: tx("Swords and crowns", "חרבות וכתרים"), line: tx("Nobody had a phone, and it was still complicated.", "לא היו טלפונים, וגם אז הכול היה מסובך.")},

	// The calendar.
	{id: "horror", group: byMood, season: &span{1010, 1107}, fits: genre("horror"),
		name: tx("Leave a light on", "תשאירו אור קטן"), line: tx("It's the season for it.", "זו העונה לזה.")},
	{id: "winter", group: byStory, season: &span{1205, 131}, fits: about(`snow\w*|winter|christmas|arctic|antarctic\w*|blizzard|avalanche|alaska|new year's`),
		name: tx("Cold outside", "קר בחוץ"), line: tx("Snow on the screen, tea on the table.", "שלג על המסך, תה על השולחן.")},
	{id: "summer", group: byStory, season: &span{620, 831}, fits: about(`summer|beach|vacation|resort|mediterranean|surfers?|surfing|hawaii|heat wave`),
		name: tx("Too hot to go out", "חם מדי בחוץ"), line: tx("Sun, sea and bad decisions.", "שמש, ים והחלטות לא טובות.")},
}

// personTheme is the theme of one director or actor.
func personTheme(p Person, directs bool) theme {
	t := theme{id: "actor:" + p.ID, group: byPerson, fits: func(t *Title) bool { return slices.Contains(t.leads(), p.ID) },
		name: tx("An evening with "+p.Name, "ערב עם "+p.Name), line: tx("Same face, very different people.", "אותן פנים, אנשים אחרים לגמרי.")}
	if directs {
		t.id, t.fits = "director:"+p.ID, func(t *Title) bool {
			return slices.ContainsFunc(t.Directors, func(d Person) bool { return d.ID == p.ID })
		}
		t.name, t.line = tx("In the hands of "+p.Name, "הסרטים של "+p.Name), tx("One director. You start to notice things.", "אותה יד על ההגה. מתחילים לשים לב לדברים.")
	}
	return t
}
