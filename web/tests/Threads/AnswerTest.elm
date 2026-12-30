module Threads.AnswerTest exposing (suite)

import Connection.Requests as Requests
import Dict
import Expect
import Fixtures exposing (card, emptyBoard, emptyDetail)
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.HeldShift as HeldShift
import Kit.RichText as RichText
import Main
import Page.KeyList as KeyList
import Page.Page as Page
import Set
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, disabled, id, tag, text)
import TestPage exposing (apply, flags, update, viewing)
import TestQuery exposing (dataPiece, dataState, openAttribute)
import Threads.CardView as CardView
import Threads.ShownThreads as ShownThreads
import Threads.Threads as Threads
import Threads.ThreadsFixtures exposing (appliedTo, focusOf, keyListOf, keycapOf, session, typed, typingOf, viewAfter, viewingSessions, withBoard)


suite : Test
suite =
    describe "Answer"
        [ describe "answerOf"
            (List.map
                (\( name, c, want ) ->
                    test name <|
                        \_ -> ShownThreads.answerOf c |> Expect.equal want
                )
                [ ( "an open card is open", card, CardView.Open )
                , ( "a later card is parked", { card | status = Later }, CardView.Parked )
                , ( "an answer equal to an option is picked", { card | status = Answered, answer = "9090" }, CardView.Picked "9090" )
                , ( "an answer that is no option is typed", { card | status = Answered, answer = "no, drop it" }, CardView.Typed "no, drop it" )
                ]
            )
        , test "the send button reads Send 0 answers and is disabled when nothing is answered" <|
            \_ ->
                viewingSessions [ session [ card, { card | id = "c2", status = Later } ] ]
                    |> Query.find [ dataPiece "send" ]
                    |> Expect.all
                        [ Query.has [ dataState "nothing answered" ]
                        , Query.has [ text "Send 0 answers" ]
                        , Query.find [ tag "button" ] >> Query.has [ disabled True ]
                        ]
        , test "the send button reads Send 1 answer and is enabled with one answered card" <|
            \_ ->
                viewingSessions [ session [ { card | status = Answered, answer = "8080" }, { card | id = "c2" } ] ]
                    |> Query.find [ dataPiece "send" ]
                    |> Expect.all
                        [ Query.has [ dataState "with answers" ]
                        , Query.has [ text "Send 1 answer" ]
                        , Query.find [ tag "button" ] >> Query.has [ disabled False ]
                        ]
        , test "the send button reads Send 2 answers with two answered cards, not counting sent ones" <|
            \_ ->
                viewingSessions
                    [ session
                        [ { card | status = Answered, answer = "8080" }
                        , { card | id = "c2", status = Answered, answer = "x" }
                        , { card | id = "c3", status = Sent, answer = "y" }
                        ]
                    ]
                    |> Query.find [ dataPiece "send" ]
                    |> Query.has [ text "Send 2 answers" ]
        , test "pressing an option button produces the message that answers the card with the option" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "8080" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080"))
        , test "pressing Send produces the message that sends the session" <|
            \_ ->
                viewingSessions [ session [ { card | status = Answered, answer = "8080" } ] ]
                    |> Query.find [ dataPiece "send" ]
                    |> Query.find [ tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ThreadsMsg (Threads.SendPressed "s1"))
        , test "typing in a card's field produces the message that changes its text" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (Event.input "no, drop it")
                    |> Event.expect (Page.ThreadsMsg (Threads.TypedChanged "c1" "no, drop it"))
        , test "pressing Enter in a card's field produces the message that keys in the typed answer" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ tag "textarea" ]
                    |> Event.simulate (Event.custom "keydown" (Encode.object [ ( "key", Encode.string "Enter" ), ( "shiftKey", Encode.bool False ) ]))
                    |> Event.expect (Page.ThreadsMsg (Threads.TypedKeyed "c1"))
        , test "pressing Use produces the message that uses the typed answer" <|
            \_ ->
                viewingSessions [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "Use" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ThreadsMsg (Threads.TypedUsed "c1"))
        , test "using a typed answer makes the answer request with the typed text" <|
            \_ ->
                Main.requestsFor (typed "c1" "no, drop it") (Page.ThreadsMsg (Threads.TypedUsed "c1"))
                    |> Expect.equal [ Requests.answerRequest "page-1" "page-1:1" "c1" "no, drop it" ]
        , test "using a typed answer clears the field" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> update (Page.ThreadsMsg (Threads.TypedUsed "c1"))
                    |> viewing
                    |> Query.find [ tag "textarea" ]
                    |> Query.has [ attribute (Html.Attributes.value "") ]
        , test "the field shows what was typed until it is used" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> viewing
                    |> Query.find [ tag "textarea" ]
                    |> Query.has [ attribute (Html.Attributes.value "no, drop it") ]
        , test "using a blank typed answer makes no request" <|
            \_ ->
                Main.requestsFor (typed "c1" "   ") (Page.ThreadsMsg (Threads.TypedUsed "c1"))
                    |> Expect.equal []
        , test "using an empty field makes no request" <|
            \_ ->
                Main.requestsFor withBoard (Page.ThreadsMsg (Threads.TypedUsed "c1"))
                    |> Expect.equal []
        , test "pressing an option makes the answer request with the page id the page started with" <|
            \_ ->
                Main.requestsFor (Main.init { flags | page = "page-1" } |> Tuple.first) (Page.ThreadsMsg (Threads.AnswerPressed "c1" "9090"))
                    |> Expect.equal [ Requests.answerRequest "page-1" "page-1:1" "c1" "9090" ]
        , test "pressing later makes the later request with the page id" <|
            \_ ->
                Main.requestsFor (Main.init { flags | page = "page-1" } |> Tuple.first) (Page.ThreadsMsg (Threads.LaterPressed "c2"))
                    |> Expect.equal [ Requests.laterRequest "page-1" "page-1:1" "c2" ]
        , test "pressing Send makes the send request with the page id" <|
            \_ ->
                let
                    answeredBoard : Snapshot.Snapshot
                    answeredBoard =
                        { emptyBoard | sessions = [ session [ { card | status = Answered, answer = "8080" } ] ] }

                    withAnswer : Page.Model
                    withAnswer =
                        update (TestPage.boardLoaded answeredBoard) (Main.init { flags | page = "page-1" } |> Tuple.first)
                in
                Main.requestsFor withAnswer (Page.ThreadsMsg (Threads.SendPressed "s1"))
                    |> Expect.equal [ Requests.sendRequest "page-1" "page-1:1" "s1" ]
        , test "toggling a detail open renders it with the open attribute" <|
            \_ ->
                withDetail
                    |> update (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True))
                    |> detailsOf
                    |> Query.has [ openAttribute ]
        , test "an open detail stays open after a board with a new seq" <|
            \_ ->
                withDetail
                    |> update (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True))
                    |> update (TestPage.boardLoaded { emptyBoard | seq = 3, sessions = [ session [ cardWithDetail ] ] })
                    |> detailsOf
                    |> Query.has [ openAttribute ]
        , test "toggling a detail closed removes the open attribute" <|
            \_ ->
                withDetail
                    |> update (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True))
                    |> update (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" False))
                    |> detailsOf
                    |> Query.hasNot [ openAttribute ]
        , test "opening one card's detail leaves another card's detail of the same title closed" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | sessions = [ session [ cardWithDetail, { cardWithDetail | id = "c2" } ] ] }) TestPage.fresh
                    |> update (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True))
                    |> viewing
                    |> Query.find [ id "card-c2" ]
                    |> Query.find [ tag "details" ]
                    |> Query.hasNot [ openAttribute ]
        , test "opening one detail leaves another title on the same card closed" <|
            \_ ->
                update (TestPage.boardLoaded { emptyBoard | sessions = [ session [ { card | details = [ { emptyDetail | title = "Today", body = "a", bodyDoc = RichText.fromText "a" }, { emptyDetail | title = "Later", body = "b", bodyDoc = RichText.fromText "b" } ] } ] ] }) TestPage.fresh
                    |> update (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True))
                    |> viewing
                    |> Query.findAll [ tag "details" ]
                    |> Query.index 1
                    |> Query.hasNot [ openAttribute ]
        , test "DetailsKeyed, opening and closing the details, leaves the shown option details alone" <|
            \_ ->
                let
                    shown : Page.Model
                    shown =
                        withDetail
                            |> update (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "9090"))

                    opened : Page.Model
                    opened =
                        update (Page.ThreadsMsg (Threads.DetailsKeyed "c1")) shown

                    closed : Page.Model
                    closed =
                        update (Page.ThreadsMsg (Threads.DetailsKeyed "c1")) opened
                in
                [ opened.threads.optionDetails, closed.threads.optionDetails ]
                    |> Expect.equal [ Dict.fromList [ ( "c1", "9090" ) ], Dict.fromList [ ( "c1", "9090" ) ] ]
        , test "the toggle event on a detail produces the message with its open state" <|
            \_ ->
                withDetail
                    |> viewing
                    |> Query.find [ tag "details" ]
                    |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                    |> Event.expect (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True))
        , describe "key rules no browser test runs"
            [ test "with the key list open, typing and leaving the field leaves the list open and the card focused" <|
                \_ ->
                    appliedTo [ Page.KeyListMsg KeyList.KeyListToggled, Page.ThreadsMsg (Threads.TypeKeyed "c1"), Page.ThreadsMsg (Threads.TypingLeft "c1") ]
                        |> Expect.all
                            [ keyListOf >> Expect.equal (Ok True)
                            , focusOf >> Expect.equal (Just "c1")
                            , typingOf >> Expect.equal Nothing
                            ]
            , test "picking by letter leaves the key list open" <|
                \_ ->
                    appliedTo [ Page.KeyListMsg KeyList.KeyListToggled, Page.ThreadsMsg (Threads.CardFocused "c1"), Page.ThreadsMsg (Threads.OptionKeyed "c1" "9090") ]
                        |> keyListOf
                        |> Expect.equal (Ok True)
            , test "a focused card with eight options shows keycap g on the seventh, none on the eighth, and a click picks the eighth" <|
                \_ ->
                    viewAfter
                        [ TestPage.boardLoaded
                            { emptyBoard | sessions = [ session [ { card | options = [ "o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8" ] } ] ] }
                        , Page.ThreadsMsg (Threads.CardFocused "c1")
                        ]
                        |> Query.find [ id "card-c1" ]
                        |> Query.find [ class "options" ]
                        |> Query.findAll [ tag "button" ]
                        |> Expect.all
                            [ Query.index 6 >> Query.has [ containing [ keycapOf "g" ] ]
                            , Query.index 7 >> Query.findAll [ dataPiece "keycap" ] >> Query.count (Expect.equal 0)
                            , Query.index 7 >> Event.simulate Event.click >> Event.expect (Page.ThreadsMsg (Threads.AnswerPressed "c1" "o8"))
                            ]
            , test "folding a DetailsKeyed message into a fresh page opens the card's details" <|
                \_ ->
                    Main.restore [ Page.ThreadsMsg (Threads.DetailsKeyed "c1") ] withDetail
                        |> detailsOf
                        |> Query.has [ openAttribute ]
            ]
        , describe "Enter in a card's box, by device"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            gestured row.gestures (twoCardsOn row.page)
                                |> Expect.equal row.want
                )
                [ { name = "on a phone, Enter with the Shift the phone turned on by itself answers the card and focuses the next"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both of them.", Enters "c1" True ]
                  , want = answers "c1" "Both of them." (Just "c2")
                  }
                , { name = "on a phone, Enter alone answers the card"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", Enters "c1" False ]
                  , want = answers "c1" "Both" (Just "c2")
                  }
                , { name = "on a phone, a tap on Shift then Enter makes a new line"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", ShiftUp "c1", Enters "c1" True ]
                  , want = holds "Both\n"
                  }
                , { name = "on a phone, a tap on Shift that turns the phone's own Shift off, then Enter, makes a new line"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both of them.", ShiftDown "c1", ShiftUp "c1", Enters "c1" False ]
                  , want = holds "Both of them.\n"
                  }
                , { name = "on a phone, a letter typed after a tap on Shift lets Enter answer again"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", ShiftUp "c1", Types "c1" "BothS", Enters "c1" True ]
                  , want = answers "c1" "BothS" (Just "c2")
                  }
                , { name = "on a phone, a held Shift makes a new line at each of two Enters"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", Enters "c1" True, Enters "c1" True, ShiftUp "c1" ]
                  , want = holds "Both\n\n"
                  }
                , { name = "on a phone, a Shift pressed before the box lost focus still makes a new line"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", Leaves "c1", Focuses "c1", Enters "c1" False ]
                  , want = holds "Both\n"
                  }
                , { name = "on a phone, a Shift held as the box lost focus is not held once text is typed"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", Leaves "c1", Focuses "c1", Types "c1" "Both.", Enters "c1" True ]
                  , want = answers "c1" "Both." (Just "c2")
                  }
                , { name = "on a phone, a Shift tapped in one box does not count in another"
                  , page = TestPage.phone
                  , gestures = [ Focuses "c1", Types "c1" "Both", Leaves "c1", Focuses "c2", Types "c2" "Port 8080", Leaves "c2", Focuses "c1", ShiftDown "c1", ShiftUp "c1", Leaves "c1", Focuses "c2", Enters "c2" False ]
                  , want = { sent = [ Requests.answerRequest "page-1" "page-1:1" "c2" "Port 8080" ], c1 = Just "Both", focused = Just "c2" }
                  }
                , { name = "on a computer, Enter answers the card"
                  , page = Main.init { flags | page = "page-1", touch = False } |> Tuple.first
                  , gestures = [ Focuses "c1", Types "c1" "Both", Enters "c1" False ]
                  , want = answers "c1" "Both" (Just "c2")
                  }
                , { name = "on a computer, Enter with Shift held makes a new line"
                  , page = Main.init { flags | page = "page-1", touch = False } |> Tuple.first
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", Enters "c1" True ]
                  , want = holds "Both\n"
                  }
                , { name = "on a computer, Shift pressed and let go before Enter answers the card"
                  , page = Main.init { flags | page = "page-1", touch = False } |> Tuple.first
                  , gestures = [ Focuses "c1", Types "c1" "Both", ShiftDown "c1", ShiftUp "c1", Enters "c1" False ]
                  , want = answers "c1" "Both" (Just "c2")
                  }
                ]
            )
        , describe "what the page remembers of Shift"
            [ test "a box that lost focus with Shift held no longer holds it, and still counts it as pressed" <|
                \_ ->
                    gesturedModel [ Focuses "c1", ShiftDown "c1", Leaves "c1" ] (twoCardsOn TestPage.phone)
                        |> shiftOf
                        |> Expect.equal ( [], [ "c1" ] )
            , test "a field filled from the card's typed answer no longer counts Shift as pressed" <|
                \_ ->
                    TestPage.phone
                        |> apply
                            [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ { card | status = Answered, answer = "no, drop it" } ] ] }
                            , Page.ThreadsMsg (Threads.CardFocused "c1")
                            , Page.HeldShiftMsg (HeldShift.ShiftPressed "c1")
                            , Page.HeldShiftMsg (HeldShift.ShiftReleased "c1")
                            , Page.ThreadsMsg (Threads.TypedAnswerPressed "c1")
                            ]
                        |> (\m -> ( Dict.get "c1" m.threads.typed, shiftOf m ))
                        |> Expect.equal ( Just "no, drop it", ( [], [] ) )
            , test "a field emptied by Use no longer counts Shift as pressed" <|
                \_ ->
                    twoCardsOn TestPage.phone
                        |> apply
                            [ Page.ThreadsMsg (Threads.TypedChanged "c1" "Both")
                            , Page.HeldShiftMsg (HeldShift.ShiftPressed "c1")
                            , Page.HeldShiftMsg (HeldShift.ShiftReleased "c1")
                            , Page.ThreadsMsg (Threads.TypedUsed "c1")
                            ]
                        |> shiftOf
                        |> Expect.equal ( [], [] )
            , test "a saved page brings back which boxes hold Shift and which had it pressed" <|
                \_ ->
                    twoCardsOn TestPage.phone
                        |> apply [ Page.HeldShiftMsg (HeldShift.ShiftPressed "c1"), Page.HeldShiftMsg (HeldShift.ShiftPressed "report"), Page.HeldShiftMsg (HeldShift.ShiftReleased "report") ]
                        |> Page.encodeModel
                        |> Decode.decodeValue Page.modelDecoder
                        |> Result.map shiftOf
                        |> Expect.equal (Ok ( [ "c1" ], [ "c1", "report" ] ))
            , test "a phone's page with no Shift to remember writes only the keys a page wrote before Shift was remembered" <|
                \_ ->
                    Page.encodeModel TestPage.phone
                        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
                        |> Result.map (List.map Tuple.first >> List.sort)
                        |> Expect.equal (Ok [ "bead", "board", "file", "focused", "keyList", "open", "optionDetails", "page", "reportList", "scrollPending", "typed", "typing" ])
            , test "a page saved before Shift was remembered decodes with none, and not as a phone's" <|
                \_ ->
                    Decode.decodeString Page.modelDecoder pageSavedBeforeShift
                        |> Result.map (\m -> ( m.touch, shiftOf m ))
                        |> Expect.equal (Ok ( False, ( [], [] ) ))
            , describe "restoring a filed report keeps this page's device"
                (List.map
                    (\row ->
                        test row.name <|
                            \_ ->
                                Main.init { flags | report = Just "r1", touch = row.here }
                                    |> Tuple.first
                                    |> apply [ Page.ReportLoaded (Ok { messages = [], scroll = { x = 0, y = 0 }, model = row.saved }) ]
                                    |> .touch
                                    |> Expect.equal row.here
                    )
                    [ { name = "a phone restoring a computer's page is still a phone", here = True, saved = Just (Main.init { flags | touch = False } |> Tuple.first) }
                    , { name = "a computer restoring a phone's page is still a computer", here = False, saved = Just TestPage.phone }
                    , { name = "a phone opening a report with no saved page is still a phone", here = True, saved = Nothing }
                    ]
                )
            ]
        ]


type Gesture
    = Focuses String
    | Leaves String
    | Types String String
    | ShiftDown String
    | ShiftUp String
      -- A keydown of Enter, with the event's shiftKey.
    | Enters String Bool


type alias Outcome =
    { sent : List Requests.Request, c1 : Maybe String, focused : Maybe String }


answers : String -> String -> Maybe String -> Outcome
answers id_ answer next =
    { sent = [ Requests.answerRequest "page-1" "page-1:1" id_ answer ], c1 = Nothing, focused = next }


{-| Nothing answered, and c1 focused with this text in its box.
-}
holds : String -> Outcome
holds text_ =
    { sent = [], c1 = Just text_, focused = Just "c1" }


twoCardsOn : Page.Model -> Page.Model
twoCardsOn =
    apply [ TestPage.boardLoaded { emptyBoard | sessions = [ session [ card, { card | id = "c2" } ] ] } ]


shiftOf : Page.Model -> ( List String, List String )
shiftOf m =
    ( Set.toList m.heldShift.shiftHeld, Set.toList m.heldShift.shiftPressed )


gestured : List Gesture -> Page.Model -> Outcome
gestured gestures start =
    let
        ( end, sent ) =
            List.foldl gesture ( start, [] ) gestures
    in
    { sent = sent, c1 = Dict.get "c1" end.threads.typed, focused = TestPage.focusedThread end }


gesturedModel : List Gesture -> Page.Model -> Page.Model
gesturedModel gestures start =
    List.foldl gesture ( start, [] ) gestures |> Tuple.first


{-| One thing the owner does to a card's box on the drawn page, giving the model
and the requests made so far. An Enter the box sends nothing for is the
browser's: it adds a new line to the text.
-}
gesture : Gesture -> ( Page.Model, List Requests.Request ) -> ( Page.Model, List Requests.Request )
gesture done soFar =
    case done of
        Focuses id_ ->
            fire id_ (Event.custom "focus" (Encode.object [])) soFar

        Leaves id_ ->
            soFar
                |> fire id_ (Event.custom "focusout" (Encode.object []))
                |> fire id_ (Event.custom "blur" (Encode.object []))

        Types id_ text_ ->
            fire id_ (Event.input text_) soFar

        ShiftDown id_ ->
            fire id_ (TestPage.keyDown "Shift" True) soFar

        ShiftUp id_ ->
            fire id_ (TestPage.keyUp "Shift") soFar

        Enters id_ shift ->
            case TestPage.onBox ("answer-" ++ id_) (TestPage.keyDown "Enter" shift) (Tuple.first soFar) of
                Ok msg ->
                    sending msg soFar

                Err _ ->
                    fire id_ (Event.input (Maybe.withDefault "" (Dict.get id_ (Tuple.first soFar).threads.typed) ++ "\n")) soFar


{-| The event on a card's box, which changes nothing when the box sends no message.
-}
fire : String -> ( String, Encode.Value ) -> ( Page.Model, List Requests.Request ) -> ( Page.Model, List Requests.Request )
fire id_ event soFar =
    TestPage.onBox ("answer-" ++ id_) event (Tuple.first soFar)
        |> Result.map (\msg -> sending msg soFar)
        |> Result.withDefault soFar


sending : Page.Msg -> ( Page.Model, List Requests.Request ) -> ( Page.Model, List Requests.Request )
sending msg ( m, sent ) =
    ( update msg m, sent ++ Main.requestsFor m msg )


pageSavedBeforeShift : String
pageSavedBeforeShift =
    """{"page":"page-1","board":{"seq":1,"sessions":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":null,"scrollPending":false,"keyList":false}"""


cardWithDetail : Snapshot.Card
cardWithDetail =
    { card | details = [ { emptyDetail | title = "Today", body = "We log everything at info.", bodyDoc = RichText.fromText "We log everything at info." } ] }


withDetail : Page.Model
withDetail =
    update (TestPage.boardLoaded { emptyBoard | seq = 1, sessions = [ session [ cardWithDetail ] ] }) TestPage.fresh


detailsOf : Page.Model -> Query.Single Page.Msg
detailsOf m =
    viewing m |> Query.find [ tag "details" ]
