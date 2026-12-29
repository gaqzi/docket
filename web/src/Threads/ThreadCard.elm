module Threads.ThreadCard exposing (SessionOver(..), ViewConfig, fromHome, markOf, viewCard)

{-| What a thread's card is given to draw, and what its stack says of a session
that is over or of the folder it is in. A card is drawn lazily. Every function
here is pure.
-}

import Dict
import Html exposing (Html)
import Html.Lazy
import Json.Decode as Decode
import Kit.Controls exposing (ShiftKey)
import Kit.HeldShift as HeldShift
import Kit.Keys as Keys
import Kit.RichView exposing (LinkEvent, Links, eventLinks, fromLinkEvent, mapLinks)
import Set exposing (Set)
import State.Changes.ChangedThreads as ChangedThreads
import State.Changes.ShownSnapshot exposing (calledNow, drawnCard, isLocked, removalOf)
import State.Snapshot exposing (Card, Session)
import Threads.CardView as CardView
import Threads.Press as Press
import Threads.RepeatedTitles as RepeatedTitles
import Threads.ShownThreads exposing (answerOf, hasStack, placeOf)
import Threads.Threads as Threads


{-| What a card and the mark of its session are given beside what the threads
read and hold: the press under way, held Shift and whether the page is on a
touch screen, a maker for each message a card sends, and where a press on a
link in a session's text goes.
-}
type alias ViewConfig a msg =
    { a
        | press : Press.State
        , heldShift : HeldShift.State
        , touch : Bool
        , onThreads : Threads.Msg -> msg
        , onPress : Press.Msg -> msg
        , onHeldShift : HeldShift.Msg -> msg
        , links : Session -> Links msg
    }


{-| What a card drawn lazily asks for, before it is turned into the page's
message.
-}
type Event
    = Threaded Threads.Msg
    | Pressing Press.Msg
    | Shifted HeldShift.Msg
    | Linked LinkEvent


{-| What a stack says of a session that is over: that it ended, or what
replaced it. `follow` holds the message of a press on the successor's name, and
Nothing when there is no stack to follow to.
-}
type SessionOver msg
    = Ended
    | ReplacedBy { successor : String, follow : Maybe msg }


{-| The path with the home folder it is under written as ~. A home folder of ""
or "/" leaves every path whole.
-}
fromHome : String -> String -> String
fromHome home path =
    let
        folder : String
        folder =
            if String.endsWith "/" home then
                String.dropRight 1 home

            else
                home
    in
    if folder == "" then
        path

    else if path == folder then
        "~"

    else if String.startsWith (folder ++ "/") path then
        "~" ++ String.dropLeft (String.length folder) path

    else
        path


{-| The heading of the session with that id; the id itself when the snapshot
does not hold it or the page shows it removed.
-}
calledBy : Threads.Context -> String -> String
calledBy context id =
    if removalOf context id /= Nothing then
        id

    else
        context.board.sessions
            |> List.filter (\s -> s.session == id)
            |> List.head
            |> Maybe.map (calledNow context)
            |> Maybe.withDefault id


{-| The mark of a session that was replaced or, failing that, ended. Its
successor can be followed to when the page draws a stack for it.
-}
markOf : ViewConfig a msg -> Threads.Context -> Threads.State -> Session -> Maybe (SessionOver msg)
markOf config context state session =
    case session.replacedBy of
        Just successor ->
            Just
                (ReplacedBy
                    { successor = calledBy context successor
                    , follow =
                        if hasStack (Threads.shown context state config.press) successor then
                            Just (config.onThreads (Threads.SuccessorPressed successor))

                        else
                            Nothing
                    }
                )

        Nothing ->
            if session.ended then
                Just Ended

            else
                Nothing


viewCard : ViewConfig a msg -> Threads.Context -> Threads.State -> Session -> RepeatedTitles.Above -> Int -> Card -> Html msg
viewCard config context state session above position card =
    -- Lazy, with arguments that stay the same values across keystrokes in
    -- another card, so typing redraws only the card typed in. The page's
    -- messages are put on outside the lazy node, as they are new each draw.
    let
        place : CardView.Place
        place =
            placeOf (Threads.shown context state config.press) card

        inputs : String
        inputs =
            inputsOf above (Dict.get card.id state.optionDetails) (Maybe.withDefault "" (Dict.get card.id state.typed))

        -- The value the model holds, not a new one, so that lazy sees it as is.
        earlier : CardView.Earlier
        earlier =
            Maybe.withDefault CardView.EarlierShort (Dict.get card.id state.earlier)

        seat : Int
        seat =
            seatOf position (HeldShift.shiftKey Shifted config.touch config.heldShift card.id)
    in
    Html.map (fromEvent config (config.links session))
        (case ( Maybe.andThen (Dict.get card.id) config.press, Dict.get card.id context.marks ) of
            ( Nothing, Just mark ) ->
                lazyMarkedCardView session seat mark place inputs state.open earlier context.board.prefixes

            ( Nothing, Nothing ) ->
                lazyCardView session seat card place inputs state.open earlier context.board.prefixes

            -- Lazy as well, as a node of another kind would replace the pressed one.
            ( Just held, _ ) ->
                let
                    mark : ChangedThreads.Mark
                    mark =
                        { card = drawnCard context card
                        , unsent = held.note.unsent
                        , sending = held.note.sending
                        , locked = isLocked context card.id
                        , refused = held.note.refused
                        }
                in
                lazyMarkedCardView session seat mark place inputs state.open earlier context.board.prefixes
        )


fromEvent : ViewConfig a msg -> Links msg -> Event -> msg
fromEvent config links event =
    case event of
        Threaded threadsMsg ->
            config.onThreads threadsMsg

        Pressing pressMsg ->
            config.onPress pressMsg

        Shifted heldShiftMsg ->
            config.onHeldShift heldShiftMsg

        Linked linkEvent ->
            fromLinkEvent links linkEvent


{-| A card's position and what its box is told of Shift, as one Int: lazy takes
no more than eight arguments, and compares an Int by its value. fromSeat reads
it back.
-}
seatOf : Int -> Maybe (ShiftKey msg) -> Int
seatOf position shift =
    position * 8 + (shift |> Maybe.map shiftCode |> Maybe.withDefault 0)


shiftCode : ShiftKey msg -> Int
shiftCode key =
    4
        + (if key.pressed then
            1

           else
            0
          )
        + (if key.held then
            2

           else
            0
          )


{-| The position seatOf was given, and what its Shift key said; nothing on a
computer.
-}
fromSeat : Int -> ( Int, Maybe { pressed : Bool, held : Bool } )
fromSeat seat =
    let
        code : Int
        code =
            modBy 8 seat
    in
    ( seat // 8
    , if code < 4 then
        Nothing

      else
        Just { pressed = modBy 2 code == 1, held = code >= 6 }
    )


{-| What stands above a card, the option whose details it shows and what is
typed on it, as one String: lazy takes no more than eight arguments, and
compares a String by its value. fromInputs reads it back.
-}
inputsOf : RepeatedTitles.Above -> Maybe String -> String -> String
inputsOf above shownOption typed =
    String.fromInt (String.length above)
        ++ ":"
        ++ above
        ++ (case shownOption of
                Just option ->
                    String.fromInt (String.length option) ++ ":" ++ option ++ typed

                Nothing ->
                    ":" ++ typed
           )


fromInputs : String -> { above : RepeatedTitles.Above, shownOption : Maybe String, typed : String }
fromInputs inputs =
    let
        ( above, afterAbove ) =
            takeSized inputs

        ( shownOption, typed ) =
            takeSized afterAbove
    in
    { above = Maybe.withDefault RepeatedTitles.none above, shownOption = shownOption, typed = typed }


{-| Takes a string written as its length, ":" and the string off the front;
Nothing for one written with no length.
-}
takeSized : String -> ( Maybe String, String )
takeSized inputs =
    let
        size : String
        size =
            String.indexes ":" inputs
                |> List.head
                |> Maybe.map (\colon -> String.left colon inputs)
                |> Maybe.withDefault ""

        rest : String
        rest =
            String.dropLeft (String.length size + 1) inputs
    in
    case String.toInt size of
        Just length ->
            ( Just (String.left length rest), String.dropLeft length rest )

        Nothing ->
            ( Nothing, rest )


lazyCardView : Session -> Int -> Card -> CardView.Place -> String -> Set ( String, String ) -> CardView.Earlier -> List String -> Html Event
lazyCardView =
    Html.Lazy.lazy8 (\session seat card place inputs open earlier prefixes -> cardView session seat card place inputs open earlier prefixes)


cardView : Session -> Int -> Card -> CardView.Place -> String -> Set ( String, String ) -> CardView.Earlier -> List String -> Html Event
cardView session seat card place inputs open earlier prefixes =
    CardView.card (cardConfig session seat card place inputs open earlier prefixes)


lazyMarkedCardView : Session -> Int -> ChangedThreads.Mark -> CardView.Place -> String -> Set ( String, String ) -> CardView.Earlier -> List String -> Html Event
lazyMarkedCardView =
    Html.Lazy.lazy8 (\session seat mark place inputs open earlier prefixes -> markedCardView session seat mark place inputs open earlier prefixes)


markedCardView : Session -> Int -> ChangedThreads.Mark -> CardView.Place -> String -> Set ( String, String ) -> CardView.Earlier -> List String -> Html Event
markedCardView session seat mark place inputs open earlier prefixes =
    CardView.notedCard mark (cardConfig session seat mark.card place inputs open earlier prefixes)


cardConfig :
    Session
    -> Int
    -> Card
    -> CardView.Place
    -> String
    -> Set ( String, String )
    -> CardView.Earlier
    -> List String
    -> CardView.CardConfig Event
cardConfig session seat card place inputs open earlier prefixes =
    let
        ( position, shift ) =
            fromSeat seat

        { above, shownOption, typed } =
            fromInputs inputs
    in
    { position = position
    , shift = Maybe.map (HeldShift.shiftKeyFor Shifted card.id) shift
    , card = card
    , answer = answerOf card
    , place = place
    , details = \title -> Set.member ( card.id, title ) open
    , optionDetails = shownOption
    , onPick = \answer -> Threaded (Threads.AnswerPressed card.id answer)
    , onPark = Threaded (Threads.LaterPressed card.id)
    , onType = \text -> Threaded (Threads.TypedChanged card.id text)
    , onUse = Threaded (Threads.TypedUsed card.id)
    , onEnter = Threaded (Threads.TypedKeyed card.id)
    , onButtonDown = Threaded Threads.ButtonDown
    , onToggle = \title isOpen -> Threaded (Threads.DetailToggled card.id title isOpen)
    , onFocus = Threaded (Threads.CardFocused card.id)
    , onTypedAnswer = Threaded (Threads.TypedAnswerPressed card.id)
    , onFieldFocus = Threaded (Threads.FieldFocused card.id)
    , onFieldBlur = Threaded (Threads.FieldBlurred card.id)
    , optionKeys = Keys.optionKeys
    , typed = typed
    , links = mapLinks Linked (eventLinks prefixes session.project)
    , onPress = Decode.map Pressing Press.pressDecoder
    , above = above
    , earlier =
        { content = earlier
        , onPress = Threaded (Threads.EarlierPressed card.id (card.follows |> Maybe.map .card |> Maybe.withDefault ""))
        }
    }
