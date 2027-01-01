module State.Changes.StartModel exposing (chosenAtFirst, offered)

{-| The Claude models a start offers, and the one chosen until the owner picks
another. Each value is what claude's --model takes, which Claude Code reads as
the latest version of that model.
-}


offered : List { value : String, name : String }
offered =
    [ { value = "fable", name = "Fable" }
    , { value = "opus", name = "Opus" }
    , { value = chosenAtFirst, name = "Sonnet" }
    ]


chosenAtFirst : String
chosenAtFirst =
    "sonnet"
