module Trends.VerdictBox exposing (changeOf, comparedOf, kindsLine, partOf, tooFew, viewVerdict)

{-| The box over the charts: whether the work got worse, as docket judged it. It
judges nothing and works out no number but how one is written.
-}

import Html exposing (Html, b, div, h2, p, table, td, text, tr)
import Html.Attributes exposing (attribute, colspan)
import State.Snapshot.Trends exposing (Comparison, Kind, Line, Verdict)
import Trends.Amount exposing (amount)


{-| after stands last in the box.
-}
viewVerdict : List (Html msg) -> Verdict -> Html msg
viewVerdict after verdict =
    let
        kinds : List (Html msg)
        kinds =
            List.filterMap viewKinds verdict.lines
    in
    div [ attribute "data-part" "verdict" ]
        ([ h2 [] [ text verdict.heading ]
         , table [] (List.map (viewLine verdict) verdict.lines)
         , p [ attribute "data-part" "compared" ] [ text (comparedOf verdict) ]
         ]
            ++ kinds
            ++ viewRatios kinds
            ++ viewWarning verdict
            ++ after
        )


viewLine : Verdict -> Line -> Html msg
viewLine verdict line =
    let
        cell : String -> String -> Html msg
        cell part written =
            td [ attribute "data-part" part ] [ text written ]
    in
    case line.compared of
        Just compared ->
            tr
                (if compared.mark == "worse" then
                    [ attribute "data-mark" "worse" ]

                 else
                    []
                )
                [ cell "name" line.name
                , cell "number" (amount line.unit compared.typical)
                , cell "number" ("was " ++ amount line.unit compared.was)
                , cell "number" (changeOf compared ++ partOf verdict line)
                , cell "mark" compared.mark
                ]

        Nothing ->
            tr []
                [ cell "name" line.name
                , td [ attribute "data-part" "mark", colspan 4 ]
                    [ text (tooFew verdict line) ]
                ]


{-| What a line says of a metric that too few stories have to compare.
-}
tooFew : Verdict -> Line -> String
tooFew verdict line =
    "too early to tell, " ++ String.fromInt line.have ++ " of " ++ String.fromInt verdict.needed ++ " stories have it"


{-| The change in whole percent; nothing where docket gave none.
-}
changeOf : Comparison -> String
changeOf compared =
    case compared.change of
        Just change ->
            let
                whole : Int
                whole =
                    round (abs change)

                sign : String
                sign =
                    if change < 0 && whole > 0 then
                        "-"

                    else
                        "+"
            in
            sign ++ String.fromInt whole ++ "%"

        Nothing ->
            ""


{-| How many of the stories a full comparison takes have the metric, when the
project has them all and the metric does not.
-}
partOf : Verdict -> Line -> String
partOf verdict line =
    if verdict.stories >= verdict.full && line.have < verdict.full then
        " " ++ String.fromInt line.have ++ " of " ++ String.fromInt verdict.full

    else
        ""


comparedOf : Verdict -> String
comparedOf verdict =
    if verdict.stories < verdict.needed then
        String.fromInt verdict.stories ++ " of the " ++ String.fromInt verdict.needed ++ " stories it takes to compare."

    else
        "The last " ++ String.fromInt verdict.last ++ " stories against the " ++ String.fromInt verdict.before ++ " before."


viewKinds : Line -> Maybe (Html msg)
viewKinds line =
    Maybe.map (\written -> p [ attribute "data-part" "kinds" ] [ text written ]) (kindsLine line)


{-| The tokens of a metric by kind, as a sentence; Nothing for a metric without
kinds or one not compared.
-}
kindsLine : Line -> Maybe String
kindsLine line =
    let
        written : Kind -> String
        written kind =
            kind.name
                ++ " "
                ++ amount line.unit kind.was
                ++ " to "
                ++ amount line.unit kind.typical
                ++ (if kind.worse then
                        " (worse)"

                    else
                        ""
                   )
    in
    case Maybe.map .kinds line.compared of
        Just (first :: more) ->
            Just (line.name ++ " by kind: " ++ String.join ", " (List.map written (first :: more)) ++ ".")

        _ ->
            Nothing


{-| What the kinds of tokens cost against each other, under their lines.
-}
viewRatios : List (Html msg) -> List (Html msg)
viewRatios kinds =
    if List.isEmpty kinds then
        []

    else
        [ p [ attribute "data-part" "ratios" ]
            [ text "Each token sent is counted once: new, written to the cache, or read from it. Against a new one, a token written costs 1.25 to 2 times as much, one read a tenth or less, and one of output 5 times." ]
        ]


viewWarning : Verdict -> List (Html msg)
viewWarning verdict =
    if verdict.stories >= verdict.needed && verdict.stories < verdict.full then
        [ p [ attribute "data-part" "few" ]
            [ b [] [ text ("Few stories: " ++ String.fromInt verdict.stories ++ " of " ++ String.fromInt verdict.full ++ ".") ]
            , text " With this few, the heading can be wrong by chance."
            ]
        ]

    else
        []
