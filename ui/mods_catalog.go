package ui

// catalogMod is a mod suggested before any search, explained in French.
type catalogMod struct {
	id, title, kind, help string
}

const (
	kindHandy = "Pratique"
	kindWorld = "Monde"
	kindSpeed = "Plus rapide"
)

const newAreas = " Seuls les endroits pas encore explorés changent."

// modCatalog only has mods which players do not need to install. The ids are
// those of Modrinth. Those missing for a version of Minecraft are not shown.
var modCatalog = []catalogMod{
	{"Fb4jn8m6", "FallingTree", kindHandy, "Coupe un arbre entier en cassant un seul morceau du tronc."},
	{"OhduvhIc", "VeinMiner", kindHandy, "Mine tout un filon de minerai d'un seul coup."},
	{"JrvR9OHr", "Double Doors", kindHandy, "Les deux portes d'une double porte s'ouvrent ensemble."},
	{"kOuPUitF", "Healing Campfire", kindHandy, "Rester près d'un feu de camp rend de la vie."},
	{"yn9u3ypm", "Universal Graves", kindHandy, "Quand on meurt, une tombe garde toutes nos affaires."},
	{"ghrZDhGW", "SkinRestorer", kindHandy, "Chacun peut afficher son vrai skin, même sans compte vérifié."},
	{"8oi3bsk5", "Terralith", kindWorld, "Des paysages magnifiques : canyons, volcans, îles…" + newAreas},
	{"LPjGiSO4", "Nullscape", kindWorld, "Un End bien plus grand et impressionnant." + newAreas},
	{"aKCwCJlY", "Structory", kindWorld, "Des ruines, des camps et des maisons à découvrir." + newAreas},
	{"gvQqBUqZ", "Lithium", kindSpeed, "Le serveur calcule plus vite, sans rien changer au jeu."},
	{"uXXizFIs", "FerriteCore", kindSpeed, "Le serveur utilise moins de mémoire."},
}

func catalogHelp(id string) string {
	for _, c := range modCatalog {
		if c.id == id {
			return c.help
		}
	}
	return ""
}
