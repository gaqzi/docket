module Threads.Threads exposing
    ( Context
    , Msg(..)
    , Shown
    , State
    , decoder
    , dropGoneFocus
    , dropMissingFocus
    , dropRemovedFocus
    , encode
    , endScrollWait
    , initial
    , keepRefusedTyping
    , leaveSession
    , leaveTyping
    , orderDrawn
    , reportStep
    , sendableSessionOf
    , settle
    , shown
    , stillWaiting
    , update
    , updateSeats
    )

{-| The threads: which stop the owner is on, which card they type in, what is
typed and open on them, the order and the places they were last drawn in, what a
press or a key does to them, where the page scrolls after it, and how they are
saved. Which key gives which message is ThreadKeys.elm's, and which threads show
ShownThreads.elm's. The snapshot, the marks and the queue of changes are given to
it: what it asks to be done to them is returned as effects.
-}

import Browser.Dom as Dom
import Connection.Effect exposing (Effect(..), moveTo)
import Connection.Requests as Requests
import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import Kit.SavedFields exposing (andMap, encodeMaybe)
import Kit.Scroll as Scroll exposing (Motion(..))
import Kit.Seats as Seats
import Set exposing (Set)
import State.Changes.Change as Change
import State.Changes.ChangedThreads as ChangedThreads
import State.Changes.ShownSnapshot exposing (cardsOf, drawnCard, drawnSession, isLocked, removedStacks, shownOn)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Card, Snapshot, Status(..))
import Task
import Threads.CardView as CardView
import Threads.PageOrder as PageOrder exposing (PageOrder)
import Threads.ShownThreads exposing (Briefing, ShownGroup, StackPlace(..), Stop(..), answerOf, briefingElementId, groupKeyOf, shownCard, shownCardsInOrder, shownLanes, stacks, startingAt, stopAfter, threadOf, threadsUnder, typedIn)


type alias State =
    { order : PageOrder
    , groupKeys : Dict String String -- PageOrder.groupKeys of the order, not saved
    , laidOut : Bool -- an order was drawn from an arrived board since the page opened, not saved
    , seats : List Seats.Seat -- where the page draws what it shows, not saved
    , typed : Dict String String
    , open : Set ( String, String )
    , optionDetails : Dict String String
    , earlier : Dict String CardView.Earlier -- the open quotes, by the card above which each is
    , focused : Maybe Stop
    , typing : Maybe String
    , foldedBriefings : Set ( String, String )
    , openWaiting : Set String
    , scrollPending : Bool
    , scrollAwaitsSend : Maybe String -- the session whose sent cards must leave the page before the pending scroll
    }


initial : State
initial =
    { order = PageOrder.empty
    , groupKeys = Dict.empty
    , laidOut = False
    , seats = []
    , typed = Dict.empty
    , open = Set.empty
    , optionDetails = Dict.empty
    , earlier = Dict.empty
    , focused = Nothing
    , typing = Nothing
    , foldedBriefings = Set.empty
    , openWaiting = Set.empty
    , scrollPending = False
    , scrollAwaitsSend = Nothing
    }


type Msg
    = AnswerPressed String String
    | LaterPressed String
    | TypedChanged String String
    | TypedUsed String
    | TypedKeyed String
    | SendPressed String
    | SendKeyed String
    | SuccessorPressed String
    | DetailToggled String String Bool
    | BriefingToggled String String Bool
    | WaitingToggled String Bool
    | CardFocused String
    | CardMoved String
    | BriefingMoved Briefing
    | GlideMeasured String (Maybe Float)
    | OptionKeyed String String
    | ParkKeyed String
    | UndoKeyed
    | DetailsKeyed String
    | OptionDetailsKeyed String String
    | TypeKeyed String
    | TypingLeft String
    | TypedAnswerPressed String
    | FieldFocused String
    | FieldBlurred String
    | ButtonDown -- the mouse on an option, park or Use, not yet released
    | EarlierPressed String String -- the follow-up's card id and the earlier card's
    | EarlierLoaded String (Result String Card) -- by the follow-up's card id


{-| What the threads read and do not own. page is the page's id, screen the open
section, boardArrived whether a whole snapshot has been read, and renamingStack
whether the rename box is open on a stack, not on a Work line.
-}
type alias Context =
    { page : String
    , screen : String
    , board : Snapshot
    , boardArrived : Bool
    , sync : UnsentChanges.Queue
    , marks : Dict String ChangedThreads.Mark
    , renamingStack : Bool
    }


{-| What ShownThreads.elm's and ShownSnapshot.elm's functions read of the page.
placeOf alone reads pressed, the press under way.
-}
type alias Shown pressed =
    { board : Snapshot
    , sync : UnsentChanges.Queue
    , marks : Dict String ChangedThreads.Mark
    , order : PageOrder
    , groupKeys : Dict String String
    , focused : Maybe Stop
    , typing : Maybe String
    , typed : Dict String String
    , pressed : pressed
    }


shown : Context -> State -> pressed -> Shown pressed
shown context state pressed =
    { board = context.board
    , sync = context.sync
    , marks = context.marks
    , order = state.order
    , groupKeys = state.groupKeys
    , focused = state.focused
    , typing = state.typing
    , typed = state.typed
    , pressed = pressed
    }


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        CardFocused card ->
            ( focusCard card state, [] )

        CardMoved card ->
            endingPress ( focusCard card state, moveTo (placeOfStop (ThreadStop card)) Jump )

        BriefingMoved briefing ->
            endingPress ( focusStop (BriefingStop briefing) state, moveTo (placeOfStop (BriefingStop briefing)) Jump )

        GlideMeasured key offset ->
            ( state
            , if context.screen == "board" && Maybe.map glideKey state.focused == Just key then
                [ Do (Ports.glide offset) ]

              else
                []
            )

        AnswerPressed card answer ->
            unlessLocked context card (sendAndMoveOn context (Change.Pick answer) card >> leavingBox) state

        OptionKeyed card option ->
            endingPress (unlessLocked context card (sendAndMoveOn context (Change.Pick option) card) state)

        LaterPressed card ->
            unlessLocked context card (sendAndMoveOn context Change.Park card >> leavingBox) state

        ParkKeyed card ->
            endingPress (unlessLocked context card (sendAndMoveOn context Change.Park card) state)

        UndoKeyed ->
            endingPress
                (case undoOf context of
                    Just card ->
                        ( focusCard card state, TakeBack :: moveTo (placeOfStop (ThreadStop card)) Glide )

                    Nothing ->
                        ( state, [ TakeBack ] )
                )

        SendPressed session ->
            sendStackAndMoveOn context session state

        SendKeyed session ->
            sendStackAndMoveOn context session state

        SuccessorPressed session ->
            ( state, moveTo (Scroll.Element ("stack-" ++ session)) Jump )

        DetailsKeyed card ->
            let
                keys : List ( String, String )
                keys =
                    shownCard (shown context state ()) card
                        |> Maybe.map (.details >> List.map (\d -> ( card, d.title )))
                        |> Maybe.withDefault []
            in
            if List.all (\key -> Set.member key state.open) keys then
                ( { state | open = List.foldl Set.remove state.open keys }, [] )

            else
                openDetails context card (List.foldl Set.insert state.open keys) state

        OptionDetailsKeyed card option ->
            if Dict.get card state.optionDetails == Just option then
                ( { state | optionDetails = Dict.remove card state.optionDetails }, [] )

            else
                ( { state | optionDetails = Dict.insert card option state.optionDetails }
                , moveTo (Scroll.Card card [ CardView.optionDetailsId card ]) Jump
                )

        TypeKeyed card ->
            endingPress (unlessLocked context card (typeIn context card) state)

        TypedAnswerPressed card ->
            unlessLocked context card (typeIn context card) state

        TypingLeft card ->
            ( { state | typing = Nothing }
            , [ Do (Task.attempt (\_ -> ()) (Dom.blur (answerFieldId card))) ]
            )

        FieldFocused card ->
            let
                inField : State
                inField =
                    { state | focused = Just (ThreadStop card), typing = Just card }
            in
            -- An emptied box stays empty, as coming back to the window gives it
            -- the cursor too.
            if Dict.get card state.typed == Just "" then
                ( inField, [] )

            else
                ( fillBox context card inField, [] )

        FieldBlurred card ->
            if state.typing == Just card then
                ( { state | typing = Nothing }, [] )

            else
                ( state, [] )

        ButtonDown ->
            ( state, [] )

        DetailToggled card title isOpen ->
            if isOpen then
                openDetails context card (Set.insert ( card, title ) state.open) state

            else
                ( { state | open = Set.remove ( card, title ) state.open }, [] )

        BriefingToggled session set isOpen ->
            if isOpen then
                ( { state | foldedBriefings = Set.remove ( session, set ) state.foldedBriefings }, [] )

            else
                ( { state | foldedBriefings = Set.insert ( session, set ) state.foldedBriefings }, [] )

        WaitingToggled session isOpen ->
            if isOpen then
                ( { state | openWaiting = Set.insert session state.openWaiting }, [] )

            else
                ( { state | openWaiting = Set.remove session state.openWaiting }, [] )

        TypedChanged card text ->
            ( { state | typed = Dict.insert card text state.typed }, [] )

        TypedUsed card ->
            unlessLocked context card (focusCard card >> useTyped context card >> leavingBox) state

        TypedKeyed card ->
            endingPress (unlessLocked context card (useTyped context card) state)

        EarlierPressed card earlier ->
            if Dict.member card state.earlier then
                ( { state | earlier = Dict.remove card state.earlier }, [] )

            else
                ( { state | earlier = Dict.insert card CardView.EarlierLoading state.earlier }
                , [ Ask (Requests.earlierCardRequest context.page earlier) (Requests.earlierCardResult >> EarlierLoaded card) ]
                )

        EarlierLoaded card result ->
            ( { state | earlier = withEarlierResult card result state.earlier }, [] )


{-| How a message shows in a report's steps, in the state it came to.
-}
reportStep : State -> Msg -> ReportStep.Step
reportStep state msg =
    case msg of
        AnswerPressed _ _ ->
            ReportStep.Listed "AnswerPressed"

        LaterPressed _ ->
            ReportStep.Listed "LaterPressed"

        TypedChanged _ _ ->
            ReportStep.Typing "TypedChanged"

        TypedUsed _ ->
            ReportStep.Listed "TypedUsed"

        TypedKeyed _ ->
            ReportStep.Listed "TypedKeyed"

        SendPressed _ ->
            ReportStep.Listed "SendPressed"

        SendKeyed _ ->
            ReportStep.Listed "SendKeyed"

        SuccessorPressed _ ->
            ReportStep.Listed "SuccessorPressed"

        DetailToggled _ _ _ ->
            ReportStep.Listed "DetailToggled"

        BriefingToggled session set isOpen ->
            -- A briefing drawn open toggles too, which nobody did.
            if isOpen && not (Set.member ( session, set ) state.foldedBriefings) then
                ReportStep.Unlisted "BriefingToggled"

            else
                ReportStep.Listed "BriefingToggled"

        WaitingToggled _ _ ->
            ReportStep.Listed "WaitingToggled"

        CardFocused _ ->
            ReportStep.Listed "CardFocused"

        CardMoved _ ->
            ReportStep.Listed "CardMoved"

        BriefingMoved _ ->
            ReportStep.Listed "BriefingMoved"

        GlideMeasured _ _ ->
            ReportStep.Unlisted "GlideMeasured"

        OptionKeyed _ _ ->
            ReportStep.Listed "OptionKeyed"

        ParkKeyed _ ->
            ReportStep.Listed "ParkKeyed"

        UndoKeyed ->
            ReportStep.Listed "UndoKeyed"

        DetailsKeyed _ ->
            ReportStep.Listed "DetailsKeyed"

        OptionDetailsKeyed _ _ ->
            ReportStep.Listed "OptionDetailsKeyed"

        TypeKeyed _ ->
            ReportStep.Listed "TypeKeyed"

        TypingLeft _ ->
            ReportStep.Listed "TypingLeft"

        TypedAnswerPressed _ ->
            ReportStep.Listed "ChipPressed"

        FieldFocused _ ->
            ReportStep.Listed "FieldFocused"

        FieldBlurred _ ->
            ReportStep.Listed "FieldBlurred"

        ButtonDown ->
            ReportStep.Unlisted "ButtonDown"

        EarlierPressed _ _ ->
            ReportStep.Listed "EarlierPressed"

        EarlierLoaded _ _ ->
            ReportStep.Listed "EarlierLoaded"


{-| What a card key gives: it ends a press under way too. A drag sends no
mouseup, so the press would otherwise hold folded a parked card that the
keyboard moves to. A click's own move to a card must keep the press.
-}
endingPress : ( State, List (Effect Msg) ) -> ( State, List (Effect Msg) )
endingPress =
    Tuple.mapSecond ((::) EndPress)


{-| What a click on an option, park or Use does beside: it ends typing and takes
the cursor out of the box it is in, on this card or anywhere else, as the
mousedown left it there.
-}
leavingBox : ( State, List (Effect Msg) ) -> ( State, List (Effect Msg) )
leavingBox ( state, effects ) =
    ( { state | typing = Nothing }, Do (Ports.leaveBox ()) :: effects )


{-| Holds these details open, and scrolls to those of the card that were not.
Drawing a detail already held open fires DetailToggled too, which opens nothing.
-}
openDetails : Context -> String -> Set ( String, String ) -> State -> ( State, List (Effect Msg) )
openDetails context card open state =
    ( { state | open = open }
    , if Set.size open > Set.size state.open then
        moveTo (Scroll.Card card (detailIds context card (Set.diff open state.open) state)) Jump

      else
        []
    )


{-| The element ids of the card's details among these, in the page's order.
-}
detailIds : Context -> String -> Set ( String, String ) -> State -> List String
detailIds context card opened state =
    shownCard (shown context state ()) card
        |> Maybe.map .details
        |> Maybe.withDefault []
        |> List.indexedMap Tuple.pair
        |> List.filter (\( _, detail ) -> Set.member ( card, detail.title ) opened)
        |> List.map (\( index, _ ) -> CardView.detailId card index)


{-| The session of the stack a stop is in, when that session has answers to
send.
-}
sendableSessionOf : Shown pressed -> Stop -> Maybe String
sendableSessionOf threads stop =
    let
        holds : Snapshot.Session -> Bool
        holds s =
            case stop of
                ThreadStop id ->
                    List.any (\c -> c.id == id && not (Snapshot.isGone (drawnCard threads c))) s.cards

                BriefingStop briefing ->
                    s.session == briefing.session
    in
    threads.board.sessions
        |> List.filter holds
        |> List.map .session
        |> List.filter (\session -> cardsToSend threads session /= Nothing)
        |> List.head


{-| The ids of the cards the page draws as answered in the session's stack;
Nothing when there is none, or while its Send is pending.
-}
cardsToSend : Shown pressed -> String -> Maybe (List String)
cardsToSend threads session =
    let
        answered : List String
        answered =
            threads.board.sessions
                |> List.filter (\s -> s.session == session)
                |> List.concatMap .cards
                |> List.filter (\c -> (drawnCard threads c).status == Answered)
                |> List.map .id
    in
    if UnsentChanges.sending session threads.sync /= Nothing || List.isEmpty answered then
        Nothing

    else
        Just answered


{-| Brings the order and the seats up to what the page shows after a message,
given what it was before it.
-}
settle : ( Context, State ) -> Context -> State -> State
settle ( before, held ) context state =
    -- The order follows the marks, and the seats follow the order.
    orderAgainIfNeeded before context state
        |> leaveGoneBriefing context
        |> updateSeats context
        |> forgetSeats (shown before held ()) context


{-| Takes the owner off a briefing that no shown thread stands under any more.
A briefing has nothing typed, so no dialog opens.
-}
leaveGoneBriefing : Context -> State -> State
leaveGoneBriefing context state =
    case state.focused of
        Just (BriefingStop briefing) ->
            if List.any (List.member (BriefingStop briefing)) (stacks (shown context state ())) then
                state

            else
                { state | focused = Nothing }

        _ ->
            state


{-| Lays the page out again when the message changed the marks, which hide and
show cards, or the stacks shown as removed, whose line can go with no new
snapshot.
-}
orderAgainIfNeeded : Context -> Context -> State -> State
orderAgainIfNeeded before context state =
    if before.marks /= context.marks || removedStacks before /= removedStacks context then
        orderDrawn context state

    else
        state


{-| Brings the order the keyboard goes up to the cards the page draws, so that it
holds no hidden card. A stack shown as removed keeps its cards
here, so that a refused remove finds them in their places. The first order drawn
from an arrived board is the first layout of the page.
-}
orderDrawn : Context -> State -> State
orderDrawn context state =
    let
        layout : PageOrder.Layout
        layout =
            if state.laidOut then
                PageOrder.LaterLayout

            else
                PageOrder.FirstLayout

        order : PageOrder
        order =
            PageOrder.updateKeeping layout (removedStacks context) (List.map (drawnSession context) context.board.sessions) state.order
    in
    { state | order = order, groupKeys = PageOrder.groupKeys state.groupKeys order, laidOut = state.laidOut || context.boardArrived }


{-| Brings the seats up to what the page now shows.
-}
updateSeats : Context -> State -> State
updateSeats context state =
    let
        threads : Shown ()
        threads =
            shown context state ()
    in
    { state | seats = Seats.update (List.map (seenProject threads) (shownLanes threads)) state.seats }


seenProject : Shown pressed -> ( String, List ( String, StackPlace ) ) -> Seats.Seen
seenProject threads ( project, entries ) =
    let
        seenGroup : ShownGroup -> Seats.Seen
        seenGroup { first, cards } =
            Seats.Seen (groupKeyOf threads first) (List.map (\c -> Seats.Seen c.id []) cards)

        seenEntry : ( String, StackPlace ) -> Seats.Seen
        seenEntry ( session, entry ) =
            case entry of
                Stacked _ groups ->
                    Seats.Seen session (List.map seenGroup groups)

                Gone _ ->
                    Seats.Seen session []
    in
    Seats.Seen project (List.map seenEntry entries)


{-| Drops the empty seats when the message put a snapshot on the page and found
no shown card focused: a card that is not drawn has no field to blur. With the
rename box open on a stack they stay, as dropping one would move the stack and
take the cursor from the box.
-}
forgetSeats : Shown pressed -> Context -> State -> State
forgetSeats before context state =
    if (before.focused |> Maybe.andThen threadOf |> Maybe.andThen (shownCard before)) == Nothing && not context.renamingStack && before.board /= context.board then
        { state | seats = Seats.forget state.seats }

    else
        state


answerFieldId : String -> String
answerFieldId card =
    "answer-" ++ card


{-| Typing carries on only when focus lands on the card being typed in.
-}
typingAfterFocus : Stop -> Maybe String -> Maybe String
typingAfterFocus stop typing =
    if Maybe.map ThreadStop typing == Just stop then
        typing

    else
        Nothing


{-| The threads with the owner's attention on that card.
-}
focusCard : String -> State -> State
focusCard card =
    focusStop (ThreadStop card)


{-| The threads with the owner's attention on that stop.
-}
focusStop : Stop -> State -> State
focusStop stop state =
    { state | focused = Just stop, typing = typingAfterFocus stop state.typing }


{-| What a glide to a stop is measured under.
-}
glideKey : Stop -> String
glideKey stop =
    case stop of
        ThreadStop card ->
            card

        BriefingStop briefing ->
            briefingElementId briefing


{-| What the page scrolls to for a stop.
-}
placeOfStop : Stop -> Scroll.Target
placeOfStop stop =
    case stop of
        ThreadStop card ->
            Scroll.Card card []

        BriefingStop briefing ->
            Scroll.Briefing (briefingElementId briefing)


{-| After an answer, focus moves to the stop after the answered card, or to the
answered card when there is none after it.
-}
moveOn : Context -> String -> State -> State
moveOn context card state =
    let
        answered : Stop
        answered =
            ThreadStop card

        moved : State
        moved =
            focusStop (Maybe.withDefault answered (stopAfter (shown context { state | focused = Just answered } ()) 1)) state
    in
    { moved | scrollPending = True }


{-| Sends a pick or a park, however it was made, moves on from its card and
glides to the card moved on to. A click leaves the browser's focus on its button,
which would pull focus back or send again, so the card's buttons are blurred.
-}
sendAndMoveOn : Context -> Change.Action -> String -> State -> ( State, List (Effect Msg) )
sendAndMoveOn context action card state =
    let
        moved : State
        moved =
            moveOn context card state
    in
    ( moved
    , Made { card = card, action = action, shown = shownOn context card }
        :: blurButtons context card state
        ++ glideToFocused moved
    )


{-| Glides to where the owner is; no scroll when nowhere.
-}
glideToFocused : State -> List (Effect msg)
glideToFocused state =
    state.focused
        |> Maybe.map (\stop -> moveTo (placeOfStop stop) Glide)
        |> Maybe.withDefault []


{-| Sends the session's answered cards. When that changes where the owner is, it
ends any typing, blurs the buttons of a card moved from, as sendAndMoveOn does,
glides to the new card or briefing, and has that scroll made again on a
snapshot shown once the sent cards have left the page.
-}
sendStackAndMoveOn : Context -> String -> State -> ( State, List (Effect Msg) )
sendStackAndMoveOn context session state =
    let
        threads : Shown ()
        threads =
            shown context state ()
    in
    case cardsToSend threads session of
        Just cards ->
            let
                sent : Effect Msg
                sent =
                    Made (Change.draft (Change.Send { session = session, cards = cards }))

                active : Maybe Stop
                active =
                    activeAfterSend threads session state.focused
            in
            if active == state.focused then
                ( state, [ sent ] )

            else
                let
                    moved : State
                    moved =
                        { state | focused = active, typing = Nothing, scrollPending = True, scrollAwaitsSend = Just session }
                in
                ( moved
                , sent
                    :: (state.focused
                            |> Maybe.andThen threadOf
                            |> Maybe.map (\card -> blurButtons context card state)
                            |> Maybe.withDefault []
                       )
                    ++ glideToFocused moved
                )

        Nothing ->
            ( state, [ Acted ] )


{-| Where to be after a send of the session's stack, on the page as it is when
sent: where the owner is while that is in another stack, is an open card, or is a
briefing with an open card under it; else at the first open card from the top of
the sent stack on, going on from the top of the page, or at its briefing when
that card is the top one under it; nowhere when no card is open.
-}
activeAfterSend : Shown pressed -> String -> Maybe Stop -> Maybe Stop
activeAfterSend threads session focused =
    let
        cards : List Card
        cards =
            List.map (drawnCard threads) (shownCardsInOrder threads)

        stackCards : List String
        stackCards =
            cardIdsOf session threads.board

        isOpen : Card -> Bool
        isOpen card =
            card.status == Open

        isInStack : Card -> Bool
        isInStack card =
            List.member card.id stackCards

        isKept : Stop -> Bool
        isKept stop =
            case stop of
                ThreadStop id ->
                    List.any (\card -> card.id == id && (isOpen card || not (isInStack card))) cards

                BriefingStop briefing ->
                    briefing.session /= session || List.any (\card -> isOpen card && List.member card.id (threadsUnder threads briefing)) cards

        fromSentStack : () -> List Card
        fromSentStack () =
            cards
                |> List.indexedMap Tuple.pair
                |> List.filter (Tuple.second >> isInStack)
                |> List.head
                |> Maybe.map (\( top, _ ) -> List.drop top cards)
                |> Maybe.withDefault cards
    in
    if Maybe.map isKept focused == Just True then
        focused

    else
        (fromSentStack () ++ cards)
            |> List.filter isOpen
            |> List.head
            |> Maybe.map (.id >> startingAt (List.concat (stacks threads)))


cardIdsOf : String -> Snapshot -> List String
cardIdsOf session board =
    cardsOf { board | sessions = List.filter (\s -> s.session == session) board.sessions }
        |> List.map .id


blurButtons : Context -> String -> State -> List (Effect msg)
blurButtons context card state =
    shownCard (shown context state ()) card
        |> Maybe.map CardView.buttonIds
        |> Maybe.withDefault []
        |> List.map (Dom.blur >> Task.attempt (\_ -> ()) >> Do)


{-| Leaves the page as it is when a pending Send has locked the card.
-}
unlessLocked : Context -> String -> (State -> ( State, List (Effect Msg) )) -> State -> ( State, List (Effect Msg) )
unlessLocked context card act state =
    if isLocked context card then
        ( state, [] )

    else
        act state


{-| Fills the card's box and puts the cursor in it.
-}
typeIn : Context -> String -> State -> ( State, List (Effect Msg) )
typeIn context card state =
    ( fillBox context card { state | focused = Just (ThreadStop card), typing = Just card }
    , [ Do (Task.attempt (\_ -> ()) (Dom.focus (answerFieldId card))) ]
    )


{-| Puts the card's typed answer back in its box, to be edited. A box keeps any
text it holds, and a locked card's gets none.
-}
fillBox : Context -> String -> State -> State
fillBox context card state =
    if typedIn state card /= "" || isLocked context card then
        state

    else
        case Maybe.map (drawnCard context >> answerOf) (shownCard (shown context state ()) card) of
            Just (CardView.Typed answer) ->
                { state | typed = Dict.insert card answer state.typed }

            _ ->
                state


{-| Sends the typed answer and moves on, leaving the field. A blank field only
clears it.
-}
useTyped : Context -> String -> State -> ( State, List (Effect Msg) )
useTyped context card state =
    let
        emptied : State
        emptied =
            { state | typed = Dict.remove card state.typed }
    in
    case typedAnswer state card of
        Nothing ->
            ( emptied, [] )

        Just answer ->
            let
                ( moved, sendAndScroll ) =
                    sendAndMoveOn context (Change.Typed answer) card state
            in
            ( { moved | typed = emptied.typed, typing = Nothing }
            , Do (Task.attempt (\_ -> ()) (Dom.blur (answerFieldId card))) :: sendAndScroll
            )


{-| What is typed for the card; a blank answer is none, and changes nothing.
-}
typedAnswer : State -> String -> Maybe String
typedAnswer state card =
    Dict.get card state.typed
        |> Maybe.andThen
            (\answer ->
                if String.trim answer == "" then
                    Nothing

                else
                    Just answer
            )


{-| The card that the owner's undo goes to.
-}
undoOf : Context -> Maybe String
undoOf context =
    UnsentChanges.undo context.page context.board.undo (shownOn context) context.sync
        |> Maybe.andThen Tuple.first


{-| A refused typed answer goes back in its field, unless the owner has typed
there since.
-}
keepRefusedTyping : Change.Reply -> Change.Change -> State -> State
keepRefusedTyping reply replied state =
    case ( reply, replied.action ) of
        ( Change.Refused _, Change.Typed answer ) ->
            if String.trim (Maybe.withDefault "" (Dict.get replied.card state.typed)) == "" then
                { state | typed = Dict.insert replied.card answer state.typed }

            else
                state

        _ ->
            state


{-| Ends any typing; the owner stays on the card.
-}
leaveTyping : State -> State
leaveTyping state =
    { state | typing = Nothing }


{-| Ends the wait of a pending scroll, unless the send it waits for is still
pending and the page still draws one of its cards, and scrolls to the card the
owner is on. It stops no glide under way, as a move by a press or a key does: the
browser turns the glide to the new offset, and a stop would stutter it.
-}
endScrollWait : Context -> State -> ( State, List (Effect msg) )
endScrollWait context state =
    if Maybe.map (isSendOnPage context) state.scrollAwaitsSend == Just True then
        ( state, [] )

    else
        ( { state | scrollPending = False, scrollAwaitsSend = Nothing }
        , case ( state.scrollPending, state.focused ) of
            ( True, Just stop ) ->
                [ ScrollTo (placeOfStop stop) Glide ]

            _ ->
                []
        )


{-| Whether the session's Send is pending and the page still draws one of its
cards, neither sent nor withdrawn.
-}
isSendOnPage : Context -> String -> Bool
isSendOnPage context session =
    let
        sending : List String
        sending =
            Maybe.withDefault [] (UnsentChanges.sending session context.sync)
    in
    cardsOf context.board
        |> List.any (\card -> List.member card.id sending && not (Snapshot.isGone (drawnCard context card)))


{-| Takes the owner's attention off a card of the session; what is typed stays.
-}
leaveSession : String -> Snapshot -> State -> State
leaveSession session board state =
    let
        isTheirs : Stop -> Bool
        isTheirs stop =
            case stop of
                ThreadStop id ->
                    board.sessions
                        |> List.filter (\s -> s.session == session)
                        |> List.concatMap .cards
                        |> List.any (\c -> c.id == id)

                -- leaveGoneBriefing drops it once the stack is not shown
                BriefingStop _ ->
                    False
    in
    if Maybe.map isTheirs state.focused == Just True then
        { state | focused = Nothing, typing = Nothing }

    else
        state


{-| Clears focus and typing when the changes to the snapshot remove the focused
card's session, and says so of a card typed in, which opens the dialog of a lost
thread, as a whole snapshot without it does.
-}
dropRemovedFocus : Snapshot -> Snapshot -> State -> ( State, Maybe { sent : Bool } )
dropRemovedFocus changes board state =
    let
        left : State
        left =
            changes.sessions
                |> List.filter .removed
                |> List.foldl (\s -> leaveSession s.session board) state
    in
    ( left
    , if left.typing == state.typing then
        Nothing

      else
        Just { sent = False }
    )


{-| Clears focus, typing and typed text when the focused card is now withdrawn,
and focus and typing when the card typed in is now sent, which only another page
can have done: this page's own Send ends the typing. Says whether the owner's
attention left a card that went, and whether it was sent.
-}
dropGoneFocus : Snapshot -> State -> ( State, Maybe { sent : Bool } )
dropGoneFocus board state =
    let
        is : Status -> String -> Bool
        is status id =
            List.any (\c -> c.id == id && c.status == status) (cardsOf board)
    in
    if Maybe.map (is Sent) state.typing == Just True then
        ( { state | focused = Nothing, typing = Nothing }, Just { sent = True } )

    else
        dropFocusIf (is Withdrawn) state


{-| The same when a whole snapshot does not hold the focused card at all, as it
leaves withdrawn cards out. Not for changes, which leave out what did not change.
-}
dropMissingFocus : Snapshot -> State -> ( State, Maybe { sent : Bool } )
dropMissingFocus board state =
    dropFocusIf (\id -> not (List.any (\c -> c.id == id) (cardsOf board))) state


{-| Clears focus, typing and the focused card's typed text when its id matches,
and says so.
-}
dropFocusIf : (String -> Bool) -> State -> ( State, Maybe { sent : Bool } )
dropFocusIf gone state =
    case state.focused of
        Just (ThreadStop id) ->
            if gone id then
                ( { state | focused = Nothing, typing = Nothing, typed = Dict.remove id state.typed }, Just { sent = False } )

            else
                ( state, Nothing )

        -- a briefing has nothing typed; see leaveGoneBriefing
        Just (BriefingStop _) ->
            ( state, Nothing )

        Nothing ->
            ( state, Nothing )


{-| Keeps open only the messages of sessions the snapshot shows still waiting,
so that the message of a later wait starts folded.
-}
stillWaiting : Snapshot -> State -> State
stillWaiting board state =
    { state
        | openWaiting =
            board.sessions
                |> List.filter (\session -> session.waiting /= Nothing)
                |> List.map .session
                |> Set.fromList
                |> Set.intersect state.openWaiting
    }


{-| The open quotes with the reply put in the one that waits for it; a quote
folded since it asked stays folded. A good reply also replaces a refusal, as
the failure may be of an earlier press's request.
-}
withEarlierResult : String -> Result String Card -> Dict String CardView.Earlier -> Dict String CardView.Earlier
withEarlierResult card result quotes =
    case ( Dict.get card quotes, result ) of
        ( Just CardView.EarlierLoading, Ok loaded ) ->
            Dict.insert card (CardView.EarlierShown loaded) quotes

        ( Just (CardView.EarlierRefused _), Ok loaded ) ->
            Dict.insert card (CardView.EarlierShown loaded) quotes

        ( Just CardView.EarlierLoading, Err why ) ->
            Dict.insert card (CardView.EarlierRefused why) quotes

        _ ->
            quotes


{-| Leaves out the group keys and the seats, which come of what the page shows.
-}
encode : State -> List ( String, Encode.Value )
encode state =
    [ ( "typed", Encode.dict identity Encode.string state.typed )
    , ( "open"
      , Encode.set
            (\( card, title ) -> Encode.object [ ( "card", Encode.string card ), ( "title", Encode.string title ) ])
            state.open
      )
    , ( "optionDetails", Encode.dict identity Encode.string state.optionDetails )
    , ( "focused", Maybe.withDefault Encode.null (Maybe.map encodeStop state.focused) )
    , ( "typing", encodeMaybe state.typing )
    , ( "scrollPending", Encode.bool state.scrollPending )
    ]
        ++ encodeFoldedBriefings state.foldedBriefings
        ++ encodeOpenWaiting state.openWaiting
        ++ encodeOrder state.order
        ++ encodeScrollAwaitsSend state.scrollAwaitsSend
        ++ encodeOpenQuotes state.earlier


{-| A thread's stop is saved as its id, as pages saved before stops hold it; a
briefing's as its session and set.
-}
encodeStop : Stop -> Encode.Value
encodeStop stop =
    case stop of
        ThreadStop card ->
            Encode.string card

        BriefingStop briefing ->
            Encode.object [ ( "session", Encode.string briefing.session ), ( "set", Encode.string briefing.set ) ]


{-| The folded briefings; nothing when none is, as a page saved before them,
which opens with every briefing open.
-}
encodeFoldedBriefings : Set ( String, String ) -> List ( String, Encode.Value )
encodeFoldedBriefings foldedBriefings =
    if Set.isEmpty foldedBriefings then
        []

    else
        [ ( "foldedBriefings"
          , Encode.set
                (\( session, set ) -> Encode.object [ ( "session", Encode.string session ), ( "set", Encode.string set ) ])
                foldedBriefings
          )
        ]


{-| The sessions with an open waiting message; nothing when none is, as a page
saved before them.
-}
encodeOpenWaiting : Set String -> List ( String, Encode.Value )
encodeOpenWaiting openWaiting =
    if Set.isEmpty openWaiting then
        []

    else
        [ ( "openWaiting", Encode.set Encode.string openWaiting ) ]


{-| The order the page keeps; nothing when none, as a page saved before it.
-}
encodeOrder : PageOrder -> List ( String, Encode.Value )
encodeOrder order =
    if List.isEmpty order then
        []

    else
        [ ( "layout", PageOrder.encode order ) ]


{-| The send a scroll waits for; nothing when none is, as a page saved before
it.
-}
encodeScrollAwaitsSend : Maybe String -> List ( String, Encode.Value )
encodeScrollAwaitsSend awaited =
    awaited
        |> Maybe.map (\session -> [ ( "scrollAwaitsSend", Encode.string session ) ])
        |> Maybe.withDefault []


{-| Nothing is written when no quote is open.
-}
encodeOpenQuotes : Dict String CardView.Earlier -> List ( String, Encode.Value )
encodeOpenQuotes quotes =
    if Dict.isEmpty quotes then
        []

    else
        [ ( "earlier", Encode.dict identity encodeEarlier quotes ) ]


encodeEarlier : CardView.Earlier -> Encode.Value
encodeEarlier content =
    case content of
        CardView.EarlierShort ->
            Encode.null

        CardView.EarlierLoading ->
            Encode.object [ ( "loading", Encode.bool True ) ]

        CardView.EarlierShown card ->
            Encode.object [ ( "card", Snapshot.encodeCard card ) ]

        CardView.EarlierRefused why ->
            Encode.object [ ( "error", Encode.string why ) ]


stopDecoder : Decoder Stop
stopDecoder =
    Decode.oneOf
        [ Decode.map ThreadStop Decode.string
        , Decode.map2 (\session set -> BriefingStop { session = session, set = set })
            (Decode.field "session" Decode.string)
            (Decode.field "set" Decode.string)
        ]


{-| Reads what encode wrote; the group keys and the seats are left to be drawn up
from what the page shows.
-}
decoder : Decoder State
decoder =
    Decode.succeed
        (\typed open optionDetails focused typing scrollPending savedOrder foldedBriefings openWaiting scrollAwaitsSend earlier ->
            { initial
                | order = Maybe.withDefault PageOrder.empty savedOrder
                , typed = typed
                , open = open
                , optionDetails = optionDetails
                , earlier = earlier
                , focused = focused
                , typing = typing
                , foldedBriefings = foldedBriefings
                , openWaiting = openWaiting
                , scrollPending = scrollPending
                , scrollAwaitsSend = scrollAwaitsSend
            }
        )
        |> andMap (Decode.field "typed" (Decode.dict Decode.string))
        |> andMap
            (Decode.field "open"
                (Decode.map Set.fromList
                    (Decode.list (Decode.map2 Tuple.pair (Decode.field "card" Decode.string) (Decode.field "title" Decode.string)))
                )
            )
        |> andMap (Decode.field "optionDetails" (Decode.dict Decode.string))
        |> andMap (Decode.field "focused" (Decode.nullable stopDecoder))
        |> andMap (Decode.field "typing" (Decode.nullable Decode.string))
        |> andMap (Decode.oneOf [ Decode.field "scrollPending" Decode.bool, Decode.succeed False ])
        -- A report saved before the order was kept has none: today's order is the deliberate fallback.
        |> andMap (Decode.oneOf [ Decode.field "layout" (Decode.map Just PageOrder.decoder), Decode.succeed Nothing ])
        |> andMap
            (Decode.oneOf
                [ Decode.field "foldedBriefings"
                    (Decode.map Set.fromList
                        (Decode.list (Decode.map2 Tuple.pair (Decode.field "session" Decode.string) (Decode.field "set" Decode.string)))
                    )
                , Decode.succeed Set.empty
                ]
            )
        |> andMap (Decode.oneOf [ Decode.field "openWaiting" (Decode.map Set.fromList (Decode.list Decode.string)), Decode.succeed Set.empty ])
        |> andMap (Decode.oneOf [ Decode.field "scrollAwaitsSend" (Decode.map Just Decode.string), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "earlier" (Decode.dict earlierDecoder), Decode.succeed Dict.empty ])


earlierDecoder : Decoder CardView.Earlier
earlierDecoder =
    Decode.oneOf
        [ Decode.null CardView.EarlierShort
        , Decode.map (\_ -> CardView.EarlierLoading) (Decode.field "loading" Decode.bool)
        , Decode.map CardView.EarlierShown (Decode.field "card" Snapshot.cardDecoder)
        , Decode.map CardView.EarlierRefused (Decode.field "error" Decode.string)
        ]
