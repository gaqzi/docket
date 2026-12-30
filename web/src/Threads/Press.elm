module Threads.Press exposing (Context, Held, Msg(..), Note, State, decoder, encodePressed, initial, pressDecoder, pressSubscriptions, pressesHeard, reportStep, strayMoveDecoder, update)

{-| How a press keeps a card's shape until it ends: what is held of each shown
card, when the mouse is listened to, and how it is saved.
-}

import Browser.Events
import Connection.Effect exposing (Effect)
import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.ReportStep as ReportStep
import Kit.SavedFields exposing (encodeMaybe)
import State.Changes.ChangedThreads as ChangedThreads
import State.Changes.ShownSnapshot exposing (drawnCard)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot exposing (Snapshot)
import Threads.CardView as CardView
import Threads.PageOrder exposing (PageOrder)
import Threads.ShownThreads exposing (Stop, answerOf, placeOf, shownCard, shownCardsInOrder, threadOf)


{-| How the shown cards were drawn when the press under way began; nothing
outside a press.
-}
type alias State =
    Maybe (Dict String Held)


initial : State
initial =
    Nothing


{-| How a press found a card drawn: its shape and its marks.
-}
type alias Held =
    { drawn : CardView.Drawn
    , note : Note
    }


{-| The lines a card's marks add to it.
-}
type alias Note =
    { unsent : Bool
    , sending : Bool
    , refused : Maybe String
    }


type Msg
    = PressStarted
    | PressEnded


{-| What a press reads and does not own: the threads as the page shows them, and
whether the queue is unsettled.
-}
type alias Context =
    { board : Snapshot
    , sync : UnsentChanges.Queue
    , marks : Dict String ChangedThreads.Mark
    , order : PageOrder
    , focused : Maybe Stop
    , typing : Maybe String
    , typed : Dict String String
    , unsettled : Bool
    }


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        PressStarted ->
            ( recordPress context state, [] )

        PressEnded ->
            ( Nothing, [] )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        PressStarted ->
            ReportStep.Listed "PressStarted"

        PressEnded ->
            ReportStep.Listed "PressEnded"


{-| The mouse events that matter: the start of a press while a card could change
shape before it ends, and the end of a press that recorded the shapes.
-}
pressesHeard : Context -> State -> { start : Bool, release : Bool }
pressesHeard context state =
    { start = focusedIsSettled context || context.unsettled
    , release = state /= Nothing
    }


{-| Heard only while a press can matter, so a report does not fill with every
click. A drag or a context menu takes the mouseup, so a move with no button down
ends the press too.
-}
pressSubscriptions : Context -> State -> Sub Msg
pressSubscriptions context state =
    let
        heard : { start : Bool, release : Bool }
        heard =
            pressesHeard context state
    in
    Sub.batch
        [ if heard.start then
            Browser.Events.onMouseDown pressDecoder

          else
            Sub.none
        , if heard.release then
            Sub.batch
                [ Browser.Events.onMouseUp (Decode.succeed PressEnded)
                , Browser.Events.onMouseMove strayMoveDecoder
                ]

          else
            Sub.none
        ]


{-| Starts a press for the primary button only, as no other button clicks.
-}
pressDecoder : Decoder Msg
pressDecoder =
    Decode.field "button" Decode.int
        |> Decode.andThen
            (\button ->
                if button == 0 then
                    Decode.succeed PressStarted

                else
                    Decode.fail "not the primary button"
            )


{-| Ends the press on a mouse move with no button down; fails while one is down.
-}
strayMoveDecoder : Decoder Msg
strayMoveDecoder =
    Decode.field "buttons" Decode.int
        |> Decode.andThen
            (\buttons ->
                if buttons == 0 then
                    Decode.succeed PressEnded

                else
                    Decode.fail "a button is down"
            )


{-| Whether the focused card is answered or parked, so that it changes shape when
the focus leaves it.
-}
focusedIsSettled : Context -> Bool
focusedIsSettled context =
    context.focused
        |> Maybe.andThen threadOf
        |> Maybe.andThen (shownCard context)
        |> Maybe.map (\card -> answerOf (drawnCard context card) /= CardView.Open)
        |> Maybe.withDefault False


{-| How the press now starting finds every shown card drawn, so that each keeps
that shape until the release; nothing when no card could change shape, as none
can unless the page listens for the press or a card is drawn without controls.
During a press it records the shapes already held.
-}
recordPress : Context -> State -> State
recordPress context state =
    let
        heard : { start : Bool, release : Bool }
        heard =
            pressesHeard context state

        drawn : List ( String, Held )
        drawn =
            shownCardsInOrder context
                |> List.map
                    (\card ->
                        ( card.id
                        , { drawn =
                                CardView.drawnAs (answerOf (drawnCard context card))
                                    (placeOf
                                        { board = context.board
                                        , sync = context.sync
                                        , marks = context.marks
                                        , order = context.order
                                        , focused = context.focused
                                        , typing = context.typing
                                        , typed = context.typed
                                        , pressed = state
                                        }
                                        card
                                    )
                          , note = shownNote context state card.id
                          }
                        )
                    )

        isBare : ( String, Held ) -> Bool
        isBare ( _, held ) =
            not (held.drawn.controls || held.drawn.folded)
    in
    if heard.start || heard.release || List.any isBare drawn then
        Just (Dict.fromList drawn)

    else
        Nothing


{-| The marks' lines the card shows: those a press holds, else the queue's.
-}
shownNote : Context -> State -> String -> Note
shownNote context state id =
    case Maybe.andThen (Dict.get id) state of
        Just held ->
            held.note

        Nothing ->
            Dict.get id context.marks
                |> Maybe.map (\mark -> { unsent = mark.unsent, sending = mark.sending, refused = mark.refused })
                |> Maybe.withDefault { unsent = False, sending = False, refused = Nothing }


{-| The saved press; nothing outside one, as a page saved before presses were
recorded.
-}
decoder : Decoder State
decoder =
    Decode.oneOf [ Decode.field "pressed" (Decode.map Just (Decode.dict heldDecoder)), Decode.succeed Nothing ]


{-| How the shown cards were drawn when the press began; nothing outside a press,
as a page saved before presses were recorded.
-}
encodePressed : State -> List ( String, Encode.Value )
encodePressed pressed =
    case pressed of
        Just cards ->
            [ ( "pressed", Encode.dict identity encodeHeld cards ) ]

        Nothing ->
            []


encodeHeld : Held -> Encode.Value
encodeHeld held =
    Encode.object
        [ ( "folded", Encode.bool held.drawn.folded )
        , ( "controls", Encode.bool held.drawn.controls )
        , ( "typed", encodeMaybe held.drawn.typed )
        , ( "unsent", Encode.bool held.note.unsent )
        , ( "sending", Encode.bool held.note.sending )
        , ( "refused", encodeMaybe held.note.refused )
        ]


heldDecoder : Decoder Held
heldDecoder =
    Decode.map2 Held
        (Decode.map3 CardView.Drawn
            (Decode.field "folded" Decode.bool)
            (Decode.field "controls" Decode.bool)
            (Decode.field "typed" (Decode.nullable Decode.string))
        )
        (Decode.map3 Note
            (Decode.field "unsent" Decode.bool)
            (Decode.field "sending" Decode.bool)
            (Decode.field "refused" (Decode.nullable Decode.string))
        )
