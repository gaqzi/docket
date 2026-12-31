module Trends.BuiltAsOneList exposing (viewBuiltAsOne)

{-| The epics that were built as one, under the charts: docket picks and orders
them, and no chart has them.
-}

import Html exposing (Html, div, p, text)
import Html.Attributes exposing (attribute)
import State.Snapshot.Trends exposing (BuiltEpic)
import Trends.Amount exposing (amount)


{-| epicId draws an epic's id. Nothing with no epic to list.
-}
viewBuiltAsOne : (String -> Html msg) -> List BuiltEpic -> List (Html msg)
viewBuiltAsOne epicId epics =
    let
        line : BuiltEpic -> Html msg
        line epic =
            p [ attribute "data-part" "built" ]
                [ text "Built as one: "
                , epicId epic.id
                , text (" (" ++ epic.title ++ "), " ++ amount "minutes" (toFloat epic.workingMinutes) ++ ", " ++ amount "tokens" epic.tokens ++ " tokens")
                ]
    in
    if List.isEmpty epics then
        []

    else
        [ div [ attribute "data-part" "built-as-one" ] (List.map line epics) ]
