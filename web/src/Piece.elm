module Piece exposing (Answer(..), card)

import Board
import Html exposing (Attribute, Html, article, button, details, div, input, span, summary, text)
import Html.Attributes exposing (attribute, class, placeholder)
import Html.Events exposing (on, onClick, onInput)
import Json.Decode as Decode


{-| How a card is answered: not yet, by picking an option, by typing, or parked.
-}
type Answer
    = Open
    | Picked String
    | Typed String
    | Parked


{-| One card, drawn from the state and the messages it is given, never the model.
`details` says whether a detail, by its title, is shown open.
-}
card :
    { position : Int
    , card : Board.Card
    , answer : Answer
    , details : String -> Bool
    , onPick : String -> msg
    , onPark : msg
    , onType : String -> msg
    , onUse : msg
    , onToggle : String -> Bool -> msg
    }
    -> Html msg
card config =
    article
        [ class "card"
        , attribute "data-piece" "card"
        , attribute "data-state" (stateName config.answer)
        , attribute "data-place" "none"
        ]
        [ span [ class "position" ] [ text (String.fromInt config.position) ]
        , div []
            ([ viewHeading config.answer config.card.question
             , div [ class "why" ] [ text config.card.recommendation ]
             , div [ class "why" ] [ text config.card.why ]
             , div [ class "options" ] (List.indexedMap (viewOption config.answer config.onPick) config.card.options)
             ]
                ++ viewTyped config.answer
                ++ [ div [ class "actions" ]
                        [ button [ onClick config.onPark ] [ text "park" ]
                        , input [ placeholder "Or type an answer", onInput config.onType ] []
                        , button [ onClick config.onUse ] [ text "Use" ]
                        ]
                   ]
                ++ List.map (viewDetail config.details config.onToggle) config.card.details
            )
        ]


stateName : Answer -> String
stateName answer =
    case answer of
        Open ->
            "open"

        Picked _ ->
            "answered, picked"

        Typed _ ->
            "answered, typed"

        Parked ->
            "parked"


viewHeading : Answer -> String -> Html msg
viewHeading answer question =
    case answer of
        Open ->
            div [ attribute "data-part" "question", class "question" ] [ text question ]

        Picked _ ->
            div [] [ viewQuestion "question" question, viewAnswered ]

        Typed _ ->
            div [] [ viewQuestion "question" question, viewAnswered ]

        Parked ->
            div []
                [ viewQuestion "question question-parked" question
                , span [ attribute "data-part" "tag", class "tag" ] [ text "parked" ]
                ]


viewQuestion : String -> String -> Html msg
viewQuestion classes question =
    span [ attribute "data-part" "question", class classes ] [ text question ]


viewAnswered : Html msg
viewAnswered =
    span [ class "answered-label" ] [ text "Answered" ]


viewOption : Answer -> (String -> msg) -> Int -> String -> Html msg
viewOption answer onPick index option =
    let
        label =
            if index == 0 then
                option ++ " (suggested)"

            else
                option
    in
    case answer of
        Picked picked ->
            if option == picked then
                button [ class "option option-picked", onClick (onPick option) ] [ text (label ++ " ✓") ]

            else
                button [ class "option option-dimmed", onClick (onPick option) ] [ text label ]

        _ ->
            button [ class "option", onClick (onPick option) ] [ text label ]


viewTyped : Answer -> List (Html msg)
viewTyped answer =
    case answer of
        Typed typed ->
            [ div [ class "chip-typed" ] [ span [ class "chip-name" ] [ text "Typed" ], text (typed ++ " ✓") ] ]

        _ ->
            []


viewDetail : (String -> Bool) -> (String -> Bool -> msg) -> Board.Detail -> Html msg
viewDetail isOpen onToggle detail =
    details
        ((if isOpen detail.title then
            [ attribute "open" "" ]

          else
            []
         )
            ++ [ on "toggle" (Decode.map (onToggle detail.title) (Decode.at [ "target", "open" ] Decode.bool)) ]
        )
        [ summary [] [ text detail.title ]
        , div [] [ text detail.body ]
        ]
