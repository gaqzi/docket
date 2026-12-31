module Trends.StandOutList exposing (Events, overTimes, viewStandOut)

{-| The stories that stand out, under the numbers of the box: docket picks and
orders them, and the list has the first of them until the rest are asked for.
-}

import Html exposing (Html, button, div, h3, table, td, text, tr)
import Html.Attributes exposing (attribute, disabled, title, type_)
import Html.Events exposing (onClick)
import Kit.RichView as RichView
import State.Changes.Start exposing (canSend)
import State.Snapshot.Trends exposing (Number, Standout)
import Trends.Amount exposing (amount, tenths)


{-| onDiscuss is Nothing where no session can be started, and onMore asks for
the rest of the list.
-}
type alias Events msg =
    { onBead : String -> msg
    , onBeadHover : String -> RichView.Anchor -> msg
    , onBeadLeave : msg
    , onDiscuss : Maybe (Standout -> msg)
    , onMore : msg
    }


{-| How many stand in the list before the rest are asked for.
-}
listedAtFirst : Int
listedAtFirst =
    5


{-| What a story that stands out took of the typical one, in words.
-}
overTimes : Float -> String
overTimes factor =
    if factor == 2 then
        "over twice"

    else
        "over " ++ String.fromFloat factor ++ " times"


{-| Nothing with no story to list. factor is how many times the typical one a
story takes more than to stand out.
-}
viewStandOut : Events msg -> Float -> Bool -> List Standout -> List (Html msg)
viewStandOut events factor all standing =
    if List.isEmpty standing then
        []

    else
        let
            shown : List Standout
            shown =
                if all then
                    standing

                else
                    List.take listedAtFirst standing

            more : Int
            more =
                List.length standing - List.length shown
        in
        [ div [ attribute "data-part" "standing-out" ]
            (h3 [] [ text ("Took " ++ overTimes factor ++ " the typical story") ]
                :: table [] (List.map (viewRow events) shown)
                :: (if more > 0 then
                        [ button [ type_ "button", attribute "data-part" "more", onClick events.onMore ] [ text (String.fromInt more ++ " more") ] ]

                    else
                        []
                   )
            )
        ]


viewRow : Events msg -> Standout -> Html msg
viewRow events story =
    let
        cell : String -> List (Html msg) -> Html msg
        cell part children =
            td [ attribute "data-part" part ] children

        number : Number -> Html msg
        number n =
            cell "number" [ text (amount n.unit n.value) ]

        discuss : List (Html.Attribute msg)
        discuss =
            if not (canSend story.id) then
                [ disabled True, title "docket can't send this id to a session" ]

            else
                case events.onDiscuss of
                    Just ask ->
                        [ onClick (ask story) ]

                    Nothing ->
                        [ disabled True ]
    in
    tr [ attribute "data-part" "outlier" ]
        (cell "id" [ RichView.beadLink events story.id [ text story.id ] ]
            :: cell "title" [ text story.title ]
            :: List.map number story.numbers
            ++ [ cell "times" [ text (tenths story.times ++ " times the usual " ++ String.toLower story.by) ]
               , cell "ask"
                    [ button ([ type_ "button", attribute "data-part" "discuss", attribute "aria-label" ("Discuss " ++ story.id) ] ++ discuss) [ text "Discuss" ] ]
               ]
        )
