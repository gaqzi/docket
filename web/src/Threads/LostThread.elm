module Threads.LostThread exposing (LostThread, Msg(..), State, decoder, dialog, encodeLost, escapeIgnoredFor, inertBehind, initial, lostThreadKeyDecoder, reportStep, update, viewLost, whenGone)

{-| The dialog that opens when the thread the owner types in goes: what it holds,
the keys it takes, how it is saved and how it is drawn.
-}

import Connection.Effect exposing (Effect)
import Dict exposing (Dict)
import Html exposing (Html, button, div, p, text)
import Html.Attributes exposing (attribute, class, tabindex)
import Html.Events exposing (onClick)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Keys as Keys
import Kit.ReportStep as ReportStep
import State.Changes.ShownSnapshot exposing (cardsOf)
import State.Snapshot exposing (Snapshot)
import Threads.ShownThreads exposing (typedIn)


{-| The dialog open since the thread typed in went; nothing while none is.
-}
type alias State =
    Maybe LostThread


initial : State
initial =
    Nothing


{-| The thread that went while the owner typed in it, as the dialog shows it.
-}
type alias LostThread =
    { card : String
    , question : String
    , typed : String
    , sent : Bool -- sent from another page, not withdrawn
    , escapable : Bool -- open long enough that Esc is meant for the dialog
    }


type Msg
    = LostThreadEscapable String
    | LostThreadClosed


{-| How long, in milliseconds, the dialog of a lost thread ignores Esc, which the
owner may have pressed to leave the field that went.
-}
escapeIgnoredFor : Float
escapeIgnoredFor =
    500


update : Msg -> State -> ( State, List (Effect Msg) )
update msg state =
    case msg of
        LostThreadEscapable card ->
            ( Maybe.map
                (\lost -> { lost | escapable = lost.escapable || lost.card == card })
                state
            , []
            )

        LostThreadClosed ->
            ( Nothing, [] )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        LostThreadEscapable _ ->
            ReportStep.Listed "LostThreadEscapable"

        LostThreadClosed ->
            ReportStep.Listed "LostThreadClosed"


{-| The dialog for the card being typed in, which goes now; the one already open
when none is typed in. Read before the typing ends and while the page's snapshot
still holds the card.
-}
whenGone : Bool -> { page | board : Snapshot, typing : Maybe String, typed : Dict String String, lost : State } -> State
whenGone sent model =
    case model.typing |> Maybe.andThen (\id -> List.head (List.filter (\c -> c.id == id) (cardsOf model.board))) of
        Just card ->
            Just { card = card.id, question = card.question, typed = typedIn model card.id, sent = sent, escapable = False }

        Nothing ->
            model.lost


{-| With the dialog of a lost thread open, Esc closes it, once it has been open
for escapeIgnoredFor and unless the key is held down from before; no other key
does anything.
-}
lostThreadKeyDecoder : LostThread -> Decoder Msg
lostThreadKeyDecoder lost =
    Keys.event
        |> Decode.andThen
            (\named ->
                if lost.escapable && Maybe.andThen (Keys.lookup Keys.Page) named == Just Keys.Close then
                    Keys.notRepeated |> Decode.map (\() -> LostThreadClosed)

                else
                    Decode.fail "the dialog takes this key"
            )


{-| The saved dialog; none is open in a page saved before it.
-}
decoder : Decoder State
decoder =
    Decode.oneOf [ Decode.field "lost" (Decode.map Just lostDecoder), Decode.succeed Nothing ]


{-| The dialog of a lost thread; nothing when none is open, as a page saved
before it.
-}
encodeLost : State -> List ( String, Encode.Value )
encodeLost held =
    case held of
        Just lost ->
            [ ( "lost"
              , Encode.object
                    [ ( "card", Encode.string lost.card )
                    , ( "question", Encode.string lost.question )
                    , ( "typed", Encode.string lost.typed )
                    , ( "sent", Encode.bool lost.sent )
                    , ( "escapable", Encode.bool lost.escapable )
                    ]
              )
            ]

        Nothing ->
            []


lostDecoder : Decoder LostThread
lostDecoder =
    Decode.map5 LostThread
        (Decode.field "card" Decode.string)
        (Decode.field "question" Decode.string)
        (Decode.field "typed" Decode.string)
        (Decode.field "sent" Decode.bool)
        (Decode.field "escapable" Decode.bool)


{-| The dialog of a lost thread; an empty node while none is open. It stands
beside the page, which takes no focus or click while it is open.
-}
viewLost : (Msg -> msg) -> State -> Html msg
viewLost toMsg held =
    case held of
        Just lost ->
            dialog { question = lost.question, typed = lost.typed, sent = lost.sent, onClose = toMsg LostThreadClosed }

        Nothing ->
            text ""


{-| Keeps the page behind the dialog of a lost thread from taking the browser's
focus, and with it Enter and Space, or a click.
-}
inertBehind : State -> List (Html.Attribute msg)
inertBehind lost =
    if lost == Nothing then
        []

    else
        [ Html.Attributes.attribute "inert" "" ]


{-| The dialog that says the thread being typed in went, over the whole page, with
its question, what was typed, if anything, and an OK button. The button is left
out of the keyboard's focus order, so that Enter and Space never press it.
-}
dialog : { question : String, typed : String, sent : Bool, onClose : msg } -> Html msg
dialog config =
    let
        words : String
        words =
            if config.sent then
                "This thread was sent from another page while you were typing"

            else
                "This thread was withdrawn while you were typing"
    in
    div [ class "lost-thread-cover" ]
        [ div
            [ class "lost-thread"
            , attribute "data-piece" "lost-thread"
            , attribute "data-state" "default"
            , attribute "role" "alertdialog"
            , attribute "aria-modal" "true"
            , attribute "aria-label" words
            ]
            [ p [ attribute "data-part" "notice" ] [ text words ]
            , p [ attribute "data-part" "question", class "question" ] [ text config.question ]
            , if String.trim config.typed == "" then
                text ""

              else
                p [ attribute "data-part" "typed" ] [ text config.typed ]
            , button [ attribute "data-part" "close", tabindex -1, onClick config.onClose ] [ text "OK" ]
            ]
        ]
