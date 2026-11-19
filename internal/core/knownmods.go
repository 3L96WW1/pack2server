package core

import (
	"path/filepath"
	"strings"
	"unicode"
)

type knownRule struct {
	Aliases []string
	Name    string
	Risky   bool
}

// knownClientRules is a conservative offline fallback for mods that do not
// declare their side in metadata. It only contains mods that are not required
// by a dedicated server. Online Modrinth data, when enabled, takes precedence
// over this list for jars that are indexed.
var knownClientRules = []knownRule{
	{Aliases: []string{"sodium"}, Name: "Sodium", Risky: true},
	{Aliases: []string{"sodium-extra", "sodiumextras"}, Name: "Sodium Extra", Risky: true},
	{Aliases: []string{"reeses-sodium-options"}, Name: "Reese's Sodium Options"},
	{Aliases: []string{"sodium-shadowy-path-blocks"}, Name: "Sodium Shadowy Path Blocks"},
	{Aliases: []string{"sodium-dynamic-lights", "sodiumdynamiclights"}, Name: "Sodium Dynamic Lights"},
	{Aliases: []string{"iris"}, Name: "Iris Shaders", Risky: true},
	{Aliases: []string{"iris-flywheel-compat"}, Name: "Iris Flywheel Compat"},
	{Aliases: []string{"oculus"}, Name: "Oculus", Risky: true},
	{Aliases: []string{"embeddium"}, Name: "Embeddium", Risky: true},
	{Aliases: []string{"rubidium"}, Name: "Rubidium", Risky: true},
	{Aliases: []string{"magnesium"}, Name: "Magnesium", Risky: true},
	{Aliases: []string{"magnesium-extras"}, Name: "Magnesium Extras"},
	{Aliases: []string{"optifine"}, Name: "OptiFine", Risky: true},
	{Aliases: []string{"optifabric"}, Name: "OptiFabric", Risky: true},
	{Aliases: []string{"nvidium"}, Name: "Nvidium", Risky: true},
	{Aliases: []string{"canvas"}, Name: "Canvas Renderer", Risky: true},
	{Aliases: []string{"entityculling", "entity-culling"}, Name: "Entity Culling", Risky: true},
	{Aliases: []string{"immediatelyfast"}, Name: "ImmediatelyFast", Risky: true},
	{Aliases: []string{"dynamiclights", "dynamic-lights"}, Name: "Dynamic Lights", Risky: true},
	{Aliases: []string{"lambdynlights", "lambdabettergrass"}, Name: "LambDynamicLights / LambdaBetterGrass"},
	{Aliases: []string{"cullleaves", "cull-leaves"}, Name: "Cull Leaves"},
	{Aliases: []string{"betterfps"}, Name: "BetterFps"},
	{Aliases: []string{"fps-reducer", "fpsreducer"}, Name: "FPS Reducer"},
	{Aliases: []string{"smoothboot"}, Name: "Smooth Boot"},
	{Aliases: []string{"fastload"}, Name: "FastLoad"},
	{Aliases: []string{"borderlessfullscreen", "borderless-mining", "fullscreenwindowed"}, Name: "无边框全屏"},
	{Aliases: []string{"betterthirdperson"}, Name: "Better Third Person", Risky: true},
	{Aliases: []string{"firstpersonmodel"}, Name: "First Person Model", Risky: true},
	{Aliases: []string{"notenoughanimations"}, Name: "Not Enough Animations", Risky: true},
	{Aliases: []string{"eatinganimation"}, Name: "Eating Animation"},
	{Aliases: []string{"3dskinlayers", "skinlayers3d"}, Name: "3D Skin Layers", Risky: true},
	{Aliases: []string{"figura"}, Name: "Figura", Risky: true},
	{Aliases: []string{"cameraoverhaul"}, Name: "Camera Overhaul", Risky: true},
	{Aliases: []string{"shoulder-surfing-reloaded"}, Name: "Shoulder Surfing Reloaded"},
	{Aliases: []string{"smoothswapping"}, Name: "Smooth Swapping"},
	{Aliases: []string{"holdmyitems"}, Name: "Hold My Items"},
	{Aliases: []string{"modmenu"}, Name: "Mod Menu"},
	{Aliases: []string{"catalogue"}, Name: "Catalogue"},
	{Aliases: []string{"configuredc"}, Name: "Configured"},
	{Aliases: []string{"betterf3"}, Name: "BetterF3"},
	{Aliases: []string{"blur"}, Name: "Blur"},
	{Aliases: []string{"detailarmorbar"}, Name: "Detail Armor Bar"},
	{Aliases: []string{"shulkerboxtooltip"}, Name: "Shulker Box Tooltip"},
	{Aliases: []string{"inventoryprofilesnext", "inventory-profiles-next"}, Name: "Inventory Profiles Next"},
	{Aliases: []string{"mouse-tweaks", "mousetweaks"}, Name: "Mouse Tweaks"},
	{Aliases: []string{"controlling"}, Name: "Controlling"},
	{Aliases: []string{"searchables"}, Name: "Searchables"},
	{Aliases: []string{"betteradvancements"}, Name: "Better Advancements"},
	{Aliases: []string{"toastcontrol"}, Name: "Toast Control"},
	{Aliases: []string{"packmenu"}, Name: "PackMenu"},
	{Aliases: []string{"fancymenu"}, Name: "FancyMenu"},
	{Aliases: []string{"drippyloading"}, Name: "Drippy Loading Screen"},
	{Aliases: []string{"loadingbackgrounds"}, Name: "Loading Backgrounds"},
	{Aliases: []string{"dark-loading-screen"}, Name: "Dark Loading Screen"},
	{Aliases: []string{"modmenu-badges-lib"}, Name: "Mod Menu Badges Lib"},
	{Aliases: []string{"journeymap"}, Name: "JourneyMap"},
	{Aliases: []string{"xaeros-minimap", "xaerominimap", "xaerosminimap"}, Name: "Xaero.s Minimap"},
	{Aliases: []string{"xaeros-worldmap", "xaeroworldmap", "xaerosworldmap"}, Name: "Xaero.s World Map"},
	{Aliases: []string{"litematica"}, Name: "Litematica"},
	{Aliases: []string{"malilib"}, Name: "MaLiLib"},
	{Aliases: []string{"minihud"}, Name: "MiniHUD"},
	{Aliases: []string{"tweakeroo"}, Name: "Tweakeroo"},
	{Aliases: []string{"itemscroller"}, Name: "Item Scroller"},
	{Aliases: []string{"schematica"}, Name: "Schematica"},
	{Aliases: []string{"bobby"}, Name: "Bobby"},
	{Aliases: []string{"distanthorizons", "distant-horizons"}, Name: "Distant Horizons", Risky: true},
	{Aliases: []string{"ambientsounds"}, Name: "Ambient Sounds", Risky: true},
	{Aliases: []string{"ambience"}, Name: "Ambience"},
	{Aliases: []string{"soundphysics", "sound-physics-remastered"}, Name: "Sound Physics", Risky: true},
	{Aliases: []string{"dynamic-sound-filters"}, Name: "Dynamic Sound Filters"},
	{Aliases: []string{"presencefootsteps", "presence-footsteps"}, Name: "Presence Footsteps", Risky: true},
	{Aliases: []string{"auditory"}, Name: "Auditory"},
	{Aliases: []string{"sounddeviceoptions"}, Name: "Sound Device Options"},
	{Aliases: []string{"connectedtexturesmod"}, Name: "ConnectedTexturesMod"},
	{Aliases: []string{"ctm"}, Name: "CTM"},
	{Aliases: []string{"fusion"}, Name: "Fusion Connected Textures"},
	{Aliases: []string{"continuity"}, Name: "Continuity"},
	{Aliases: []string{"indium"}, Name: "Indium"},
	{Aliases: []string{"effective"}, Name: "Effective"},
	{Aliases: []string{"fallingleaves"}, Name: "Falling Leaves"},
	{Aliases: []string{"particular"}, Name: "Particular"},
	{Aliases: []string{"visuality"}, Name: "Visuality"},
	{Aliases: []string{"make-bubbles-pop"}, Name: "Make Bubbles Pop"},
	{Aliases: []string{"entity-texture-features", "entitytexturefeatures"}, Name: "Entity Texture Features"},
	{Aliases: []string{"entity-model-features", "entitymodelfeatures"}, Name: "Entity Model Features"},
	{Aliases: []string{"fabricskyboxes"}, Name: "Fabric Skyboxes"},
	{Aliases: []string{"physicsmod", "physics-mod"}, Name: "Physics Mod", Risky: true},
	{Aliases: []string{"custom-player-models", "customplayermodels"}, Name: "Custom Player Models"},
	{Aliases: []string{"xray", "advanced-xray"}, Name: "XRay"},
	{Aliases: []string{"freecam"}, Name: "FreeCam"},
	{Aliases: []string{"fullbright"}, Name: "FullBright"},
	{Aliases: []string{"gamma-utils"}, Name: "Gamma Utils"},
	{Aliases: []string{"betterpingdisplay"}, Name: "Better Ping Display"},
	{Aliases: []string{"chat-heads", "chatheads"}, Name: "Chat Heads"},
	{Aliases: []string{"zoomify"}, Name: "Zoomify"},
	{Aliases: []string{"okzoomer"}, Name: "OkZoomer"},
	{Aliases: []string{"justzoom"}, Name: "Just Zoom"},
	{Aliases: []string{"logical-zoom"}, Name: "Logical Zoom"},
	{Aliases: []string{"autosprint"}, Name: "AutoSprint"},
	{Aliases: []string{"toggle-sprint"}, Name: "Toggle Sprint"},
	{Aliases: []string{"appleskin"}, Name: "AppleSkin"},
	{Aliases: []string{"wthit"}, Name: "WTHIT"},
	{Aliases: []string{"jade"}, Name: "Jade"},
	{Aliases: []string{"hwyla"}, Name: "Hwyla"},
	{Aliases: []string{"waila"}, Name: "Waila"},
	{Aliases: []string{"jei", "jei-plus"}, Name: "Just Enough Items"},
	{Aliases: []string{"roughly-enough-items", "rei"}, Name: "Roughly Enough Items"},
	{Aliases: []string{"emi"}, Name: "EMI"},
	{Aliases: []string{"midnightcontrols"}, Name: "MidnightControls"},
	{Aliases: []string{"controllable"}, Name: "Controllable"},
	{Aliases: []string{"controlify"}, Name: "Controlify"},
	{Aliases: []string{"capes"}, Name: "Capes"},
}

func matchKnownClient(m *Mod) *knownRule {
	modIDKey := normalizeKey(m.ModID)
	base := strings.TrimSuffix(filepath.Base(m.FileName), filepath.Ext(m.FileName))
	if base == "" {
		base = strings.TrimSuffix(filepath.Base(m.RelPath), filepath.Ext(m.RelPath))
	}
	fileKey := normalizeKey(base)

	for i := range knownClientRules {
		rule := &knownClientRules[i]
		for _, alias := range rule.Aliases {
			aliasNorm := normalizeKey(alias)
			if aliasNorm == "" {
				continue
			}
			if modIDKey == aliasNorm || fileKey == aliasNorm || strings.HasPrefix(fileKey, aliasNorm+"-") {
				return rule
			}
		}
	}
	return nil
}

func normalizeKey(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
