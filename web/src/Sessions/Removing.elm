module Sessions.Removing exposing
    ( Asked
    , Context
    , Msg(..)
    , Remove
    , Removing
    , State
    , closeOf
    , dropStaleQuestion
    , encodeRemoving
    , initial
    , removeOf
    , removedLine
    , reportStep
    , savedRemovingDecoder
    , stillHeld
    , update
    , viewClose
    , viewRemove
    , withSavedQuestion
    )

{-| Removing a session, offered on its stack and its Work line, and closing its
tab, offered only on the Work line: the open question, what the messages do to
it, how it is saved and what a stack and a line show of it. It sends nothing
itself: the changes are returned as effects, and so is leaving a removed
session's cards.
-}

import Connection.Effect exposing (Effect(..))
import Dict exposing (Dict)
import Html exposing (Html, button, div, span, text)
import Html.Attributes exposing (attribute, class)
import Html.Events exposing (onClick)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (unsentLabel)
import Kit.ReportStep as ReportStep
import State.Changes.Change as Change
import State.Changes.ChangedThreads as ChangedThreads
import State.Changes.Refusals as Refusals
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.ShownSnapshot exposing (calledNow, drawnBoard)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Session, Snapshot)


type alias State =
    Maybe Removing


initial : State
initial =
    Nothing


type Msg
    = ClosePressed String
    | RemovePressed String
    | RemoveConfirmed String
    | RemoveDeclined


{-| What removing reads and does not own. screen is the open section, and
workLabel the name on the session's Work line.
-}
type alias Context =
    { board : Snapshot
    , sync : UnsentChanges.Queue
    , marks : Dict String ChangedThreads.Mark
    , screen : String
    , workLabel : String -> Maybe String
    }


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        ClosePressed session ->
            ( state, [ Made (Change.draft (Change.Close session)) ] )

        RemovePressed session ->
            ( Just { session = session, asked = howAsked (drawnBoard context) session }, [] )

        RemoveDeclined ->
            ( Nothing, [] )

        RemoveConfirmed session ->
            ( Nothing
            , [ LeaveSession session
              , removeChange context session |> Maybe.map (Change.draft >> Made) |> Maybe.withDefault Acted
              ]
            )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        ClosePressed _ ->
            ReportStep.Listed "ClosePressed"

        RemovePressed _ ->
            ReportStep.Listed "RemovePressed"

        RemoveConfirmed _ ->
            ReportStep.Listed "RemoveConfirmed"

        RemoveDeclined ->
            ReportStep.Listed "RemoveDeclined"


{-| The open question about removing a session, with how it was asked.
-}
type alias Removing =
    { session : String
    , asked : Asked
    }


{-| What the session showed when the question was asked: the idle mark, else a
Work line that offers Remove for its landing, else only its stack.
-}
type Asked
    = UnderIdleMark
    | UnderLanding
    | OnStack


{-| How the question about removing the session is asked now, on this drawn
snapshot.
-}
howAsked : Snapshot -> String -> Asked
howAsked board session =
    if List.any (\s -> s.session == session) (Snapshot.idleSessions board) then
        UnderIdleMark

    else if RemovedSessions.offersRemove board session then
        UnderLanding

    else
        OnStack


{-| The question about removing a session, less one asked under a landing once
the process that held the session on the old snapshot is gone, or the session
has ended since. What the new snapshot alone tells is dropStaleQuestion's.
-}
stillHeld : Snapshot -> Snapshot -> State -> State
stillHeld old new removing =
    let
        runs : String -> Snapshot -> Bool
        runs session board =
            List.any (\r -> r.session == session) board.running

        ended : String -> Snapshot -> Bool
        ended session board =
            List.any (\s -> s.session == session && s.ended) board.sessions

        over : String -> Bool
        over session =
            (runs session old && not (runs session new))
                || (ended session new && not (ended session old))
    in
    case removing of
        Just question ->
            if question.asked == UnderLanding && over question.session then
                Nothing

            else
                removing

        Nothing ->
            Nothing


{-| Drops the question about removing a session once what it was asked under is
gone: the idle mark, the offer of Remove on the session's Work line, or the
stack.
-}
dropStaleQuestion : (String -> Bool) -> Context -> State -> State
dropStaleQuestion hasStack context state =
    let
        stands : Removing -> Bool
        stands question =
            case question.asked of
                UnderIdleMark ->
                    howAsked (drawnBoard context) question.session == UnderIdleMark

                UnderLanding ->
                    howAsked (drawnBoard context) question.session /= OnStack

                OnStack ->
                    hasStack question.session
    in
    case state of
        Just question ->
            if stands question then
                state

            else
                Nothing

        Nothing ->
            state


{-| The owner's removing of a session the snapshot holds, with the cards it has
that are neither sent nor withdrawn.
-}
removeChange : Context -> String -> Maybe Change.Action
removeChange context session =
    let
        onWork : Bool
        onWork =
            context.screen == "work"

        calledOnPage : Session -> String
        calledOnPage held =
            if onWork then
                Maybe.withDefault (calledNow context held) (context.workLabel session)

            else
                calledNow context held
    in
    context.board.sessions
        |> List.filter (\s -> s.session == session)
        |> List.head
        |> Maybe.map
            (\s ->
                Change.Remove
                    { session = session
                    , name = calledOnPage s
                    , project = s.project
                    , cards = s.cards |> List.filter (not << Snapshot.isGone) |> List.map .id
                    , onWork = onWork
                    }
            )


{-| The open question and how it was asked; nothing when none is, as a page saved
before it.
-}
encodeRemoving : State -> List ( String, Encode.Value )
encodeRemoving removing =
    removing
        |> Maybe.map
            (\question ->
                [ ( "removing", Encode.string question.session )
                , ( "removingAsked", encodeAsked question.asked )
                ]
            )
        |> Maybe.withDefault []


encodeAsked : Asked -> Encode.Value
encodeAsked asked =
    Encode.string
        (case asked of
            UnderIdleMark ->
                "idle"

            UnderLanding ->
                "landing"

            OnStack ->
                "stack"
        )


askedDecoder : Decoder Asked
askedDecoder =
    Decode.string
        |> Decode.andThen
            (\asked ->
                case asked of
                    "idle" ->
                        Decode.succeed UnderIdleMark

                    "landing" ->
                        Decode.succeed UnderLanding

                    "stack" ->
                        Decode.succeed OnStack

                    _ ->
                        Decode.fail ("unknown removingAsked " ++ asked)
            )


{-| The saved question, given the restored drawn snapshot: a page saved without
how it was asked takes that from the snapshot.
-}
savedRemovingDecoder : Decoder (Maybe (Snapshot -> Removing))
savedRemovingDecoder =
    let
        question : Maybe Asked -> String -> Snapshot -> Removing
        question asked session board =
            { session = session
            , asked = Maybe.withDefault (howAsked board session) asked
            }
    in
    Decode.map2 (\session asked -> Maybe.map (question asked) session)
        (Decode.oneOf [ Decode.field "removing" (Decode.map Just Decode.string), Decode.succeed Nothing ])
        (Decode.oneOf [ Decode.field "removingAsked" (Decode.map Just askedDecoder), Decode.succeed Nothing ])


{-| The saved question, read against the drawn snapshot.
-}
withSavedQuestion : Maybe (Snapshot -> Removing) -> Context -> State
withSavedQuestion saved context =
    Maybe.map (\question -> question (drawnBoard context)) saved


{-| What a session's Work line shows of closing its tab: the button, gone
once a close is asked, the mark of one not yet taken and why one was refused.
-}
closeOf : (Msg -> msg) -> Context -> Session -> { onClose : Maybe msg, unsent : Bool, refused : Maybe String }
closeOf toMsg context session =
    { onClose =
        if session.closable && not (UnsentChanges.closeAsked session.session context.sync) then
            Just (toMsg (ClosePressed session.session))

        else
            Nothing
    , unsent = UnsentChanges.closeUnsent session.session context.sync
    , refused = Refusals.why (Change.OnClose session.session) (UnsentChanges.refusals context.sync)
    }


removeOf : (Msg -> msg) -> State -> Session -> Remove msg
removeOf toMsg state session =
    { asking = Maybe.map .session state == Just session.session
    , onRemove = toMsg (RemovePressed session.session)
    , onYes = toMsg (RemoveConfirmed session.session)
    , onNo = toMsg RemoveDeclined
    }


{-| What a session's stack or Work line shows of removing the session: whether it
asks, and the messages of the press and of the answers.
-}
type alias Remove msg =
    { asking : Bool
    , onRemove : msg
    , onYes : msg
    , onNo : msg
    }


{-| What closing a session's tab shows under its Work line: the button, when
`close.onClose` holds its message, the mark of a close not yet sent and why the
last one was not applied. Always three elements, keyed "close", "unsent" and
"refused", with an empty node for one not shown.
-}
viewClose : { onClose : Maybe msg, unsent : Bool, refused : Maybe String } -> List ( String, Html msg )
viewClose close =
    let
        slot : String -> Maybe (Html msg) -> ( String, Html msg )
        slot key part =
            ( key, Maybe.withDefault (text "") part )
    in
    [ slot "close" (Maybe.map (\onClose -> button [ attribute "data-part" "close", onClick onClose ] [ text "Close tab" ]) close.onClose)
    , slot "unsent"
        (if close.unsent then
            Just (div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ])

         else
            Nothing
        )
    , slot "refused" (Maybe.map (\why -> div [ attribute "data-part" "refused", class "refused" ] [ text ("Not applied: " ++ why) ]) close.refused)
    ]


{-| The button that asks to remove the session, on its stack or under its Work
line, or, while it asks, the question with its answers.
-}
viewRemove : String -> Remove msg -> Html msg
viewRemove name remove =
    if remove.asking then
        div [ attribute "data-part" "remove-question" ]
            [ span [] [ text ("Remove " ++ name ++ " from the docket?") ]
            , button [ onClick remove.onYes ] [ text "Yes" ]
            , button [ onClick remove.onNo ] [ text "No" ]
            ]

    else
        button [ attribute "data-part" "remove", onClick remove.onRemove ] [ text "Remove" ]


{-| The line that says a session was removed, in the place of its stack or under
its Work line, with the mark of a remove not yet taken or why it was refused.
-}
removedLine : { name : String, unsent : Bool, refused : Maybe String } -> Html msg
removedLine removal =
    div [ attribute "data-part" "removed" ]
        (List.filterMap identity
            [ Just (div [] [ text ("Removed " ++ removal.name) ])
            , if removal.unsent then
                Just (div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ])

              else
                Nothing
            , Maybe.map (\why -> div [ attribute "data-part" "refused", class "refused" ] [ text ("Not sent: " ++ why) ]) removal.refused
            ]
        )
