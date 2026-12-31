module Sessions.Presets exposing (Preset, all, named)

{-| The first prompts docket keeps ready to pick when you start a session. A
prompt that runs a command begins with it, as a command runs only from there.
-}


type alias Preset =
    { name : String
    , project : String
    , prompt : String
    }


all : List Preset
all =
    [ { name = "Review reports"
      , project = "docket"
      , prompt = "/bjornstack:story-definition Review the open reports with the review-reports skill and define their stories with story-definition. Prepare them to be scheduled by docket."
      }
    ]


named : String -> Maybe Preset
named name =
    List.head (List.filter (\preset -> preset.name == name) all)
