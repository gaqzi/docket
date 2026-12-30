module Threads.StackViewTest exposing (suite)

import Expect
import Fixtures exposing (emptyBoard)
import Html
import Html.Attributes
import Kit.RichText as RichText
import Kit.RichView as RichView
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, id, tag, text)
import TestPage exposing (update, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.StackView as StackView exposing (Activity(..))
import ViewFixtures exposing (keycapLabelled, keycapPiece)


type Msg
    = SentMsg
    | OtherMsg


suite : Test
suite =
    describe "StackView"
        [ stackSuite
        , stackWaitingSuite
        , stackCountSuite
        , sendSuite
        , keycapSuiteStacks
        , boardSuite
        , lanesSuite
        ]


stackSuite : Test
stackSuite =
    describe "Piece.stack"
        [ test "an inactive stack is data-piece stack, data-state inactive" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting on the port choice" 1
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "stack")
                        , attribute (Html.Attributes.attribute "data-state" "inactive")
                        ]
        , test "an active stack is data-state active" <|
            \_ ->
                stackIn Active "story-1" "Waiting on the port choice" 1
                    |> Query.has [ attribute (Html.Attributes.attribute "data-state" "active") ]
        , test "the header shows the session name" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ dataPart "session" ]
                    |> Query.has [ exactText "session-a" ]
        , test "an inactive stack has no active label" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.hasNot [ dataPart "active-label" ]
        , test "an active stack has the label active" <|
            \_ ->
                stackIn Active "story-1" "Waiting" 1
                    |> Query.find [ tag "h3" ]
                    |> Expect.all
                        [ Query.find [ dataPart "active-label" ] >> Query.has [ exactText "active" ]
                        , Query.find [ dataPart "session" ] >> Query.has [ exactText "session-a" ]
                        ]
        , test "a source shows its name and its briefing's first line in one element" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting on the port choice" 1
                    |> Query.find [ dataPart "source" ]
                    |> Expect.all
                        [ Query.find [ dataPart "briefing" ] >> Query.has [ text "story-1", text "Waiting on the port choice" ]
                        , Query.findAll [ dataPart "briefing" ] >> Query.count (Expect.equal 1)
                        ]
        , test "nothing says blocks" <|
            \_ ->
                stackIn Active "story-1" "Waiting" 1
                    |> Query.hasNot [ text "blocks" ]
        , test "the count's figure reads answered of total" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ dataPart "count" ]
                    |> Query.find [ dataPart "figure" ]
                    |> Query.has [ exactText "1/3" ]
        , test "the count's figure is followed by its label, answered" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ dataPart "count" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ dataPart "figure" ]
                        , Query.index 1 >> Query.has [ dataPart "label", exactText "answered" ]
                        ]
        , test "the cards are drawn inside the stack" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Expect.all
                        [ Query.has [ text "card one" ]
                        , Query.has [ text "card two" ]
                        ]
        , test "each source holds its own cards and not the other source's" <|
            \_ ->
                stackOfTwoSources
                    |> Query.findAll [ dataPart "source" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0
                            >> Expect.all
                                [ Query.has [ text "story-2" ]
                                , Query.has [ text "card of two" ]
                                , Query.hasNot [ text "card of one" ]
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.has [ text "story-1" ]
                                , Query.has [ text "card of one" ]
                                , Query.hasNot [ text "card of two" ]
                                ]
                        ]
        , test "the send piece inside reflects the answered count" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 1
                    |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "send") ]
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "with answers") ]
                        , Query.find [ tag "button" ] >> Query.has [ exactText "Send 1 answer" ]
                        ]
        , test "with nothing answered the send inside is disabled" <|
            \_ ->
                stackIn Inactive "story-1" "Waiting" 0
                    |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "send") ]
                    |> Query.find [ tag "button" ]
                    |> Query.has [ attribute (Html.Attributes.disabled True) ]
        ]


stackWaitingSuite : Test
stackWaitingSuite =
    describe "Piece.stack of a waiting session"
        [ test "a stack of a session that is not waiting has no flag" <|
            \_ ->
                stackWaiting Nothing
                    |> Query.hasNot [ dataPart "waiting" ]
        , test "a long message is folded: the reason and the first line as markdown, the other blocks behind it" <|
            \_ ->
                stackWaiting
                    (messageOf
                        [ RichText.Paragraph [ RichText.Text "I'll run ", RichText.Strong [ RichText.Text "the migration" ], RichText.Text " now." ]
                        , RichText.Paragraph [ RichText.Text "Then ", RichText.Emphasis [ RichText.Text "the tests" ], RichText.Text "." ]
                        ]
                    )
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.find [ tag "details" ]
                    |> Expect.all
                        [ Query.find [ tag "summary" ] >> Query.find [ dataPart "waiting-for" ] >> Query.has [ exactText "waiting: permission prompt" ]
                        , Query.find [ tag "summary" ] >> Query.find [ dataPart "first-line" ] >> Query.find [ tag "strong" ] >> Query.has [ exactText "the migration" ]
                        , Query.find [ tag "summary" ] >> Query.hasNot [ text "the tests" ]
                        , Query.find [ dataPart "rest" ] >> Query.find [ dataPart "rich-text" ] >> Query.find [ tag "em" ] >> Query.has [ exactText "the tests" ]
                        , Query.find [ dataPart "rest" ] >> Query.hasNot [ text "the migration" ]
                        ]
        , describe "a message with no first line is behind the reason alone, whole"
            (List.map
                (\( name, doc, shown ) ->
                    test name <|
                        \_ ->
                            stackWaiting (messageOf doc)
                                |> Query.find [ dataPart "waiting" ]
                                |> Query.find [ tag "details" ]
                                |> Expect.all
                                    [ Query.find [ tag "summary" ] >> Query.find [ dataPart "waiting-for" ] >> Query.has [ exactText "waiting: permission prompt" ]
                                    , Query.find [ tag "summary" ] >> Query.hasNot [ dataPart "first-line" ]
                                    , Query.find [ dataPart "rest" ] >> Query.find [ dataPart "rich-text" ] >> Query.has shown
                                    ]
                )
                [ ( "one that starts with a table"
                  , [ RichText.Table { align = [ RichText.AlignNone ], head = [ [ RichText.Text "Table" ] ], rows = [] } ]
                  , [ tag "table" ]
                  )
                , ( "one that starts with a rule", [ RichText.Rule, RichText.Paragraph [ RichText.Text "After." ] ], [ tag "hr" ] )
                , ( "one whose first line is blank", [ RichText.Paragraph [ RichText.Break, RichText.Text "After." ] ], [ text "After." ] )
                ]
            )
        , test "a message of one line is shown as it is, with nothing to open" <|
            \_ ->
                stackWaiting (messageOf [ RichText.Paragraph [ RichText.Text "I'll run the migration now." ] ])
                    |> Query.find [ dataPart "waiting" ]
                    |> Expect.all
                        [ Query.find [ dataPart "rich-text" ] >> Query.has [ text "I'll run the migration now." ]
                        , Query.hasNot [ tag "details" ]
                        , Query.hasNot [ dataPart "first-line" ]
                        ]
        , test "bead ids in the first line and in the rest of a long message are links" <|
            \_ ->
                stackWaiting (messageOf [ RichText.Paragraph [ RichText.Text "Closing dk-7." ], RichText.Paragraph [ RichText.Text "Then dk-8." ] ])
                    |> Query.find [ dataPart "waiting" ]
                    |> Expect.all
                        [ Query.find [ dataPart "first-line" ] >> Query.has [ dataPart "bead-link" ]
                        , Query.find [ dataPart "rest" ] >> Query.has [ dataPart "bead-link" ]
                        ]
        , test "a waiting session with no message has the flag and no text under it" <|
            \_ ->
                stackWaiting (Just { waitingFor = "input needed", message = "", messageDoc = [] })
                    |> Query.find [ dataPart "waiting" ]
                    |> Expect.all
                        [ Query.find [ dataPart "waiting-for" ] >> Query.has [ exactText "waiting: input needed" ]
                        , Query.hasNot [ dataPart "rich-text" ]
                        , Query.hasNot [ tag "details" ]
                        ]
        , test "a bead id in the message is a link, as in a briefing" <|
            \_ ->
                stackWaiting (Just { waitingFor = "permission prompt", message = "Closing dk-7.", messageDoc = RichText.fromText "Closing dk-7." })
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.has [ dataPart "bead-link" ]
        , test "an absolute path under the session's project is a file link in the message" <|
            \_ ->
                stackWaiting (messageOf (RichText.fromText "see /work/p/web/a.elm:3 now"))
                    |> Query.find [ dataPart "waiting" ]
                    |> Query.find [ dataPart "file-link" ]
                    |> Query.has [ tag "a", exactText "/work/p/web/a.elm:3" ]
        ]


{-| The count is worked out in Main from the session's cards, so these rows
draw the whole page from a snapshot.
-}
stackCountSuite : Test
stackCountSuite =
    describe "a stack's count from its cards' statuses"
        [ test "a stack of three with one parked card reads \"0/3\" answered" <|
            \_ ->
                stackOfThreeWith Snapshot.Later
                    |> Query.find [ dataPart "count" ]
                    |> TestQuery.countReads "0/3"
        , test "a stack of three with one sent card reads \"0/2\" answered" <|
            \_ ->
                stackOfThreeWith Snapshot.Sent
                    |> Expect.all
                        [ Query.find [ dataPart "count" ] >> TestQuery.countReads "0/2"
                        , Query.hasNot [ id "card-c1" ]
                        ]
        ]


sendSuite : Test
sendSuite =
    describe "Piece.send"
        [ test "with answers it is data-piece send, data-state with answers" <|
            \_ ->
                sendWith 3
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "send")
                        , attribute (Html.Attributes.attribute "data-state" "with answers")
                        ]
        , test "with nothing answered it is data-state nothing answered" <|
            \_ ->
                sendWith 0
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "send")
                        , attribute (Html.Attributes.attribute "data-state" "nothing answered")
                        ]
        , test "one answer reads Send 1 answer and is enabled" <|
            \_ ->
                sendWith 1
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ exactText "Send 1 answer" ]
                        , Query.hasNot [ attribute (Html.Attributes.disabled True) ]
                        ]
        , test "three answers read Send 3 answers" <|
            \_ ->
                sendWith 3
                    |> Query.find [ tag "button" ]
                    |> Query.has [ exactText "Send 3 answers" ]
        , test "none answered reads Send 0 answers and is disabled" <|
            \_ ->
                sendWith 0
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ exactText "Send 0 answers" ]
                        , Query.has [ attribute (Html.Attributes.disabled True) ]
                        ]
        , test "pressing the button sends onSend" <|
            \_ ->
                sendWith 2
                    |> Query.find [ tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect SentMsg
        , test "not sending and not refused, it has no spinner and no refusal line" <|
            \_ ->
                sendWith 2
                    |> Expect.all
                        [ Query.findAll [ class "spinner" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ dataPart "refused" ] >> Query.count (Expect.equal 0)
                        ]
        , describe "while sending it is disabled, with a spinner and the count it sends"
            (List.map
                (\{ name, answered, sending, label } ->
                    test name <|
                        \_ ->
                            StackView.send { answered = answered, sending = Just sending, refused = Nothing, onSend = SentMsg }
                                |> Query.fromHtml
                                |> Expect.all
                                    [ Query.has [ attribute (Html.Attributes.attribute "data-state" "sending") ]
                                    , Query.findAll [ class "spinner" ] >> Query.count (Expect.equal 1)
                                    , Query.find [ tag "button" ] >> Query.has [ exactText label ]
                                    , Query.find [ tag "button" ] >> Query.has [ attribute (Html.Attributes.disabled True) ]
                                    ]
                )
                [ { name = "one answer", answered = 1, sending = 1, label = "Sending 1 answer…" }
                , { name = "two answers", answered = 2, sending = 2, label = "Sending 2 answers…" }
                , { name = "two answers with a third picked since", answered = 3, sending = 2, label = "Sending 2 answers…" }
                ]
            )
        , test "a refusal is one line below the button, which stays enabled" <|
            \_ ->
                StackView.send { answered = 1, sending = Nothing, refused = Just "nothing to send", onSend = SentMsg }
                    |> Query.fromHtml
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 0 >> Query.has [ tag "button", attribute (Html.Attributes.disabled False) ]
                        , Query.index 1 >> Query.has [ dataPart "refused", exactText "Not sent: nothing to send" ]
                        ]
        ]


keycapSuiteStacks : Test
keycapSuiteStacks =
    describe "stack keycaps"
        [ test "a stack of the card being typed in is active, labelled active, with no h l and no S-s" <|
            \_ ->
                stackIn ActiveTyping "story-1" "the briefing" 1
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "active") ]
                        , Query.find [ dataPart "active-label" ] >> Query.has [ exactText "active" ]
                        , Query.hasNot [ dataPart "stack-keys" ]
                        , Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.find [ dataPiece "send" ] >> Query.hasNot [ keycapPiece ]
                        , Query.find [ dataPiece "send" ] >> Query.has [ text "Send 1 answer" ]
                        ]
        , test "an active stack's header holds the active label and no stack keys or keycaps" <|
            \_ ->
                stackIn Active "story-1" "the briefing" 1
                    |> Query.find [ class "shead" ]
                    |> Query.find [ tag "h3" ]
                    |> Expect.all
                        [ Query.children [] >> Query.index 1 >> Query.has [ dataPart "active-label", exactText "active" ]
                        , Query.children [] >> Query.count (Expect.equal 2)
                        , Query.hasNot [ dataPart "stack-keys" ]
                        , Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        ]
        , test "an active stack's Send button holds S-s after its label, and keeps its text" <|
            \_ ->
                stackIn Active "story-1" "the briefing" 1
                    |> Query.find [ dataPiece "send" ]
                    |> Query.find [ tag "button" ]
                    |> Expect.all
                        [ Query.has [ text "Send 1 answer" ]
                        , Query.children [] >> Query.index 0 >> Query.has [ keycapLabelled "S-s" ]
                        ]
        , test "a stack starting here is inactive with no active label, and its header holds no stack keys" <|
            \_ ->
                stackIn StartingHere "story-1" "the briefing" 1
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-state" "inactive") ]
                        , Query.hasNot [ dataPart "active-label" ]
                        , Query.find [ class "shead" ] >> Query.hasNot [ dataPart "stack-keys" ]
                        , Query.find [ class "shead" ] >> Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        ]
        , test "a stack starting here has no keycap in its Send button, which keeps its text" <|
            \_ ->
                stackIn StartingHere "story-1" "the briefing" 1
                    |> Query.find [ dataPiece "send" ]
                    |> Expect.all
                        [ Query.hasNot [ keycapPiece ]
                        , Query.find [ tag "button" ] >> Query.has [ exactText "Send 1 answer" ]
                        ]
        , test "an inactive stack shows no keycap in its header or its Send button" <|
            \_ ->
                stackIn Inactive "story-1" "the briefing" 1
                    |> Expect.all
                        [ Query.findAll [ keycapPiece ] >> Query.count (Expect.equal 0)
                        , Query.hasNot [ dataPart "stack-keys" ]
                        , Query.find [ tag "button" ] >> Query.has [ exactText "Send 1 answer" ]
                        ]
        ]


boardSuite : Test
boardSuite =
    describe "Piece.board"
        [ test "the board is data-piece board, data-state default" <|
            \_ ->
                boardIn
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "board")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        ]
        , test "the project name is an h2" <|
            \_ ->
                boardIn
                    |> Query.find [ tag "h2" ]
                    |> Expect.all
                        [ Query.has [ exactText "docket" ]
                        , Query.has [ dataPart "project" ]
                        ]
        , test "the stacks sit inside the board-stacks container" <|
            \_ ->
                boardIn
                    |> Query.find [ class "board-stacks" ]
                    |> Expect.all
                        [ Query.has [ text "stack one" ]
                        , Query.has [ text "stack two" ]
                        ]
        ]


lanesSuite : Test
lanesSuite =
    describe "Piece.lanes"
        [ test "the lanes are data-piece lanes, data-state default" <|
            \_ ->
                lanesIn
                    |> Query.has
                        [ attribute (Html.Attributes.attribute "data-piece" "lanes")
                        , attribute (Html.Attributes.attribute "data-state" "default")
                        ]
        , test "the lanes hold the boards given, in their order" <|
            \_ ->
                lanesIn
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ text "lane one" ]
                        , Query.index 1 >> Query.has [ text "lane two" ]
                        ]
        ]


messageOf : RichText.Doc -> Maybe Snapshot.Waiting
messageOf doc =
    Just { waitingFor = "permission prompt", message = "as the doc reads", messageDoc = doc }


stackWaiting : Maybe Snapshot.Waiting -> Query.Single Msg
stackWaiting waiting =
    let
        base : StackView.StackConfig Msg
        base =
            ViewFixtures.stackConfig OtherMsg

        links : RichView.Links Msg
        links =
            ViewFixtures.links OtherMsg
    in
    StackView.stack
        { base
            | links =
                { links
                    | prefixes = [ "dk" ]
                    , project = "/work/p"
                }
            , waiting = waiting
            , waitingOpen = False
        }
        |> Query.fromHtml


{-| The page's one stack: c1 in the given status, c2 and c3 open.
-}
stackOfThreeWith : Snapshot.Status -> Query.Single Page.Msg
stackOfThreeWith status =
    let
        card : Snapshot.Card
        card =
            Fixtures.card

        sessions : List Snapshot.Session
        sessions =
            [ Fixtures.session [ { card | status = status }, { card | id = "c2" }, { card | id = "c3" } ] ]
    in
    update (TestPage.boardLoaded { emptyBoard | sessions = sessions }) TestPage.fresh
        |> viewing
        |> Query.find [ attribute (Html.Attributes.attribute "data-piece" "stack") ]


lanesIn : Query.Single Msg
lanesIn =
    StackView.lanes [ ( "one", Html.p [] [ Html.text "lane one" ] ), ( "two", Html.p [] [ Html.text "lane two" ] ) ]
        |> Query.fromHtml


sendWith : Int -> Query.Single Msg
sendWith answered =
    StackView.send { answered = answered, sending = Nothing, refused = Nothing, onSend = SentMsg }
        |> Query.fromHtml


stackIn : Activity -> String -> String -> Int -> Query.Single Msg
stackIn activity name briefing answered =
    let
        base : StackView.StackConfig Msg
        base =
            ViewFixtures.stackConfig OtherMsg
    in
    StackView.stack
        { base
            | session = "session-a"
            , activity = activity
            , sources =
                [ ( "one"
                  , Just
                        { name = name
                        , set = "one-set"
                        , stop = Nothing
                        , title = Nothing
                        , briefing = RichText.fromText briefing
                        , folded = False
                        , cards = [ ( "one", Html.p [] [ Html.text "card one" ] ), ( "two", Html.p [] [ Html.text "card two" ] ) ]
                        , topic = Nothing
                        , indented = False
                        , followUp = False
                        , named = True
                        , repeated = False
                        }
                  )
                ]
            , answered = answered
            , total = 3
            , sending = Nothing
        }
        |> Query.fromHtml


stackOfTwoSources : Query.Single Msg
stackOfTwoSources =
    let
        base : StackView.StackConfig Msg
        base =
            ViewFixtures.stackConfig OtherMsg
    in
    StackView.stack
        { base
            | sources =
                [ ( "two", Just { name = "story-2", set = "story-2-set", stop = Nothing, title = Nothing, briefing = RichText.fromText "the README", folded = False, cards = [ ( "two", Html.p [] [ Html.text "card of two" ] ) ], topic = Nothing, indented = False, followUp = False, named = True, repeated = False } )
                , ( "one", Just { name = "story-1", set = "story-1-set", stop = Nothing, title = Nothing, briefing = RichText.fromText "the server", folded = False, cards = [ ( "one", Html.p [] [ Html.text "card of one" ] ) ], topic = Nothing, indented = False, followUp = False, named = True, repeated = False } )
                ]
            , total = 2
        }
        |> Query.fromHtml


boardIn : Query.Single Msg
boardIn =
    StackView.board
        { project = "docket"
        , stacks = [ ( "one", Html.p [] [ Html.text "stack one" ] ), ( "two", Html.p [] [ Html.text "stack two" ] ) ]
        }
        |> Query.fromHtml
