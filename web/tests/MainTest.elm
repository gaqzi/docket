module MainTest exposing (suite)

import Api
import Board exposing (Status(..))
import Expect
import Html
import Html.Attributes
import Http
import Json.Encode as Encode
import Main
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, disabled, exactText, id, tag, text)
import Time


suite : Test
suite =
    describe "Main"
        [ test "a new ask shows within 3 seconds: the poll interval is at most 1.5 s, two polls" <|
            \_ ->
                Main.pollInterval
                    |> Expect.atMost 1500
        , test "the style-guide view draws the fourteen sample figures, no reporter button, and the board sample holds the only project heading" <|
            \_ ->
                Main.init { page = "page-1", report = Nothing, view = "style-guide" }
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 14)
                        , Query.hasNot [ id "report-button" ]
                        , Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.find [ attribute (Html.Attributes.attribute "data-piece" "board") ]
                            >> Query.find [ tag "h2" ]
                            >> Query.has [ exactText "docket" ]
                        ]
        , test "the board view draws no style-guide figure" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Expect.all
                        [ Query.findAll [ tag "figure" ] >> Query.count (Expect.equal 0)
                        , Query.has [ id "report-button" ]
                        ]
        , test "a card shows its question, recommendation and why" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Expect.all
                        [ Query.has [ text "Which port?" ]
                        , Query.has [ text "Use 8080" ]
                        , Query.has [ text "It is free on every machine." ]
                        ]
        , test "the first option is labelled suggested and the others by their text" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Expect.all
                        [ Query.has [ tag "button", text "8080 (suggested)" ]
                        , Query.has [ tag "button", text "9090" ]
                        ]
        , test "a source shows its briefing" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.has [ text "Briefing: the server story; the docs carry on" ]
        , test "each line of a briefing is its own element, the first prefixed Briefing: " <|
            \_ ->
                viewOf [ session [ { card | briefing = "The server story waits on c1; the docs carry on.\nCall: kept the default log path." } ] ]
                    |> Expect.all
                        [ Query.contains [ Html.div [] [ Html.text "Briefing: The server story waits on c1; the docs carry on." ] ]
                        , Query.contains [ Html.div [] [ Html.text "Call: kept the default log path." ] ]
                        ]
        , test "a detail is a details element with its title as summary, closed at first" <|
            \_ ->
                viewOf [ session [ { card | details = [ { title = "Today", body = "We log everything at info." } ] } ] ]
                    |> Query.find [ tag "details" ]
                    |> Expect.all
                        [ Query.has [ tag "summary", text "Today" ]
                        , Query.has [ text "We log everything at info." ]
                        , Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
                        ]
        , test "sources are listed in the order their first ask arrived, with their cards" <|
            \_ ->
                let
                    cards =
                        [ { card | id = "c1", source = "story-2" }
                        , { card | id = "c2", source = "story-1" }
                        , { card | id = "c3", source = "story-2" }
                        ]
                in
                viewOf [ session cards ]
                    |> Query.findAll [ tag "section" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0
                            >> Expect.all
                                [ Query.has [ text "story-2" ]
                                , Query.has [ id "card-c1" ]
                                , Query.has [ id "card-c3" ]
                                , Query.hasNot [ id "card-c2" ]
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.has [ text "story-1" ]
                                , Query.has [ id "card-c2" ]
                                ]
                        ]
        , test "a sent card is not shown" <|
            \_ ->
                viewOf [ session [ { card | status = Sent, answer = "9090" }, { card | id = "c2" } ] ]
                    |> Expect.all
                        [ Query.hasNot [ id "card-c1" ]
                        , Query.has [ id "card-c2" ]
                        ]
        , test "an answered card is marked answered: and the answer" <|
            \_ ->
                viewOf [ session [ { card | status = Answered, answer = "9090" } ] ]
                    |> Query.find [ class "status" ]
                    |> Query.has [ text "answered: 9090" ]
        , test "a later card is marked later" <|
            \_ ->
                viewOf [ session [ { card | status = Later } ] ]
                    |> Query.find [ class "status" ]
                    |> Query.has [ text "later" ]
        , test "an open card has no mark" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.hasNot [ class "status" ]
        , test "the send button reads Send 0 answers and is disabled when nothing is answered" <|
            \_ ->
                viewOf [ session [ card, { card | id = "c2", status = Later } ] ]
                    |> Query.find [ id "send-s1" ]
                    |> Expect.all
                        [ Query.has [ text "Send 0 answers" ]
                        , Query.has [ disabled True ]
                        ]
        , test "the send button reads Send 1 answer and is enabled with one answered card" <|
            \_ ->
                viewOf [ session [ { card | status = Answered, answer = "8080" }, { card | id = "c2" } ] ]
                    |> Query.find [ id "send-s1" ]
                    |> Expect.all
                        [ Query.has [ text "Send 1 answer" ]
                        , Query.has [ disabled False ]
                        ]
        , test "the send button reads Send 2 answers with two answered cards, not counting sent ones" <|
            \_ ->
                viewOf
                    [ session
                        [ { card | status = Answered, answer = "8080" }
                        , { card | id = "c2", status = Answered, answer = "x" }
                        , { card | id = "c3", status = Sent, answer = "y" }
                        ]
                    ]
                    |> Query.find [ id "send-s1" ]
                    |> Query.has [ text "Send 2 answers" ]
        , test "pressing an option button produces the message that answers the card with the option" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "8080" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.AnswerPressed "c1" "8080")
        , test "pressing later produces the message that puts the card off" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "later" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.LaterPressed "c1")
        , test "pressing Send produces the message that sends the session" <|
            \_ ->
                viewOf [ session [ { card | status = Answered, answer = "8080" } ] ]
                    |> Query.find [ id "send-s1" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.SendPressed "s1")
        , test "typing in a card's field produces the message that changes its text" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "input" ]
                    |> Event.simulate (Event.input "no, drop it")
                    |> Event.expect (Main.TypedChanged "c1" "no, drop it")
        , test "pressing Enter in a card's field produces the message that uses the typed answer" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "input" ]
                    |> Event.simulate (Event.custom "keydown" (Encode.object [ ( "key", Encode.string "Enter" ) ]))
                    |> Event.expect (Main.TypedUsed "c1")
        , test "pressing Use produces the message that uses the typed answer" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.find [ tag "button", containing [ text "Use" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.TypedUsed "c1")
        , test "using a typed answer makes the answer request with the typed text" <|
            \_ ->
                Main.requestsFor (typed "c1" "no, drop it") (Main.TypedUsed "c1")
                    |> Expect.equal [ Api.answerRequest "page-1" "c1" "no, drop it" ]
        , test "using a typed answer clears the field" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> Main.update (Main.TypedUsed "c1")
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ tag "input" ]
                    |> Query.has [ attribute (Html.Attributes.value "") ]
        , test "the field shows what was typed until it is used" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ tag "input" ]
                    |> Query.has [ attribute (Html.Attributes.value "no, drop it") ]
        , test "using a blank typed answer makes no request" <|
            \_ ->
                Main.requestsFor (typed "c1" "   ") (Main.TypedUsed "c1")
                    |> Expect.equal []
        , test "using an empty field makes no request" <|
            \_ ->
                Main.requestsFor withBoard (Main.TypedUsed "c1")
                    |> Expect.equal []
        , test "pressing an option makes the answer request with the page id the page started with" <|
            \_ ->
                Main.requestsFor model (Main.AnswerPressed "c1" "9090")
                    |> Expect.equal [ Api.answerRequest "page-1" "c1" "9090" ]
        , test "pressing later makes the later request with the page id" <|
            \_ ->
                Main.requestsFor model (Main.LaterPressed "c2")
                    |> Expect.equal [ Api.laterRequest "page-1" "c2" ]
        , test "pressing Send makes the send request with the page id" <|
            \_ ->
                Main.requestsFor model (Main.SendPressed "s1")
                    |> Expect.equal [ Api.sendRequest "page-1" "s1" ]
        , test "a completed action re-fetches the board" <|
            \_ ->
                Main.requestsFor model (Main.ActionDone (Ok ()))
                    |> Expect.equal [ Api.boardRequest "page-1" ]
        , test "projects are headed once each in order of first appearance, with their sessions' cards grouped under them" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", source = "story-1" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2", source = "post-7" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3", source = "story-4" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ class "project" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ class "project" ] >> Query.index 0 >> Query.has [ tag "h2", text "/work/shop", id "card-c1", id "card-c3" ]
                        , Query.findAll [ class "project" ] >> Query.index 0 >> Query.hasNot [ id "card-c2" ]
                        , Query.findAll [ class "project" ] >> Query.index 1 >> Query.has [ tag "h2", text "/work/blog", id "card-c2" ]
                        , Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "h2" ] >> Query.index 0 >> Query.has [ text "/work/shop" ]
                        , Query.findAll [ tag "h2" ] >> Query.index 1 >> Query.has [ text "/work/blog" ]
                        , Query.findAll [ tag "li" ] >> Query.index 0 >> Query.has [ id "card-c1" ]
                        , Query.findAll [ tag "li" ] >> Query.index 1 >> Query.has [ id "card-c3" ]
                        , Query.findAll [ tag "li" ] >> Query.index 2 >> Query.has [ id "card-c2" ]
                        , Query.findAll [ class "session" ] >> Query.index 0 >> Query.has [ tag "h3", text "s1", text "story-1", id "card-c1" ]
                        , Query.findAll [ class "session" ] >> Query.index 1 >> Query.has [ tag "h3", text "s3", text "story-4", id "card-c3" ]
                        , Query.findAll [ class "session" ] >> Query.index 2 >> Query.has [ tag "h3", text "s2", text "post-7", id "card-c2" ]
                        ]
        , test "projects keep the order of their first ask ever posted, even when that session is fully sent" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Sent, answer = "8080" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ tag "h2" ] >> Query.index 0 >> Query.has [ text "/work/shop" ]
                        , Query.findAll [ tag "h2" ] >> Query.index 1 >> Query.has [ text "/work/blog" ]
                        , Query.findAll [ class "project" ] >> Query.index 0 >> Query.has [ id "card-c3" ]
                        , Query.findAll [ class "project" ] >> Query.index 1 >> Query.has [ id "card-c2" ]
                        ]
        , test "a project whose sessions are all sent is not listed" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1", status = Sent, answer = "8080" } ]
                    , sessionIn "s2" "/work/blog" [ { card | id = "c2" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.hasNot [ text "/work/shop" ]
                        , Query.has [ text "/work/blog" ]
                        ]
        , test "each listed session has a heading with its id" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/shop" [ { card | id = "c1" } ]
                    , sessionIn "s3" "/work/shop" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ class "session" ] >> Query.count (Expect.equal 2)
                        , Query.findAll [ class "session" ] >> Query.index 0 >> Query.has [ tag "h3", text "s1", id "card-c1" ]
                        , Query.findAll [ tag "h3", text "s1" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ tag "h3", text "s3" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a session with no cards or only sent cards is not listed, nor a project left with no listed session" <|
            \_ ->
                viewOf
                    [ sessionIn "s1" "/work/empty" []
                    , sessionIn "s2" "/work/done" [ { card | status = Sent, answer = "8080" } ]
                    , sessionIn "s3" "/work/live" [ { card | id = "c3" } ]
                    ]
                    |> Expect.all
                        [ Query.findAll [ tag "h2" ] >> Query.count (Expect.equal 1)
                        , Query.has [ text "/work/live" ]
                        , Query.hasNot [ text "/work/empty" ]
                        , Query.hasNot [ text "/work/done" ]
                        , Query.hasNot [ id "send-s1" ]
                        , Query.hasNot [ id "send-s2" ]
                        ]
        , test "a board with the same seq as the current one leaves the page's model unchanged" <|
            \_ ->
                Main.update (Main.BoardLoaded (Ok { seq = 1, sessions = [] })) withBoard
                    |> Tuple.first
                    |> Main.encodeModel
                    |> Expect.equal (Main.encodeModel withBoard)
        , test "a board with a higher seq replaces the board" <|
            \_ ->
                withBoard
                    |> Main.update (Main.BoardLoaded (Ok { seq = 2, sessions = [ session [ { card | id = "c9" } ] ] }))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ id "card-c9" ]
                        , Query.hasNot [ id "card-c1" ]
                        ]
        , test "a board with a lower seq replaces the board" <|
            \_ ->
                withBoard
                    |> Main.update (Main.BoardLoaded (Ok { seq = 0, sessions = [ session [ { card | id = "c9" } ] ] }))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Expect.all
                        [ Query.has [ id "card-c9" ]
                        , Query.hasNot [ id "card-c1" ]
                        ]
        , test "a typed answer survives a board with a new seq" <|
            \_ ->
                typed "c1" "no, drop it"
                    |> Main.update (Main.BoardLoaded (Ok { seq = 2, sessions = [ session [ card ] ] }))
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ tag "input" ]
                    |> Query.has [ attribute (Html.Attributes.value "no, drop it") ]
        , test "toggling a detail open renders it with the open attribute" <|
            \_ ->
                withDetail
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> detailsOf
                    |> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
        , test "an open detail stays open after a board with a new seq" <|
            \_ ->
                withDetail
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> Main.update (Main.BoardLoaded (Ok { seq = 3, sessions = [ session [ cardWithDetail ] ] }))
                    |> Tuple.first
                    |> detailsOf
                    |> Query.has [ attribute (Html.Attributes.attribute "open" "") ]
        , test "toggling a detail closed removes the open attribute" <|
            \_ ->
                withDetail
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> Main.update (Main.DetailToggled "c1" "Today" False)
                    |> Tuple.first
                    |> detailsOf
                    |> Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
        , test "opening one card's detail leaves another card's detail of the same title closed" <|
            \_ ->
                Main.update (Main.BoardLoaded (Ok { seq = 1, sessions = [ session [ cardWithDetail, { cardWithDetail | id = "c2" } ] ] })) model
                    |> Tuple.first
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ id "card-c2" ]
                    |> Query.find [ tag "details" ]
                    |> Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
        , test "opening one detail leaves another title on the same card closed" <|
            \_ ->
                Main.update (Main.BoardLoaded (Ok { seq = 1, sessions = [ session [ { card | details = [ { title = "Today", body = "a" }, { title = "Later", body = "b" } ] } ] ] })) model
                    |> Tuple.first
                    |> Main.update (Main.DetailToggled "c1" "Today" True)
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.findAll [ tag "details" ]
                    |> Query.index 1
                    |> Query.hasNot [ attribute (Html.Attributes.attribute "open" "") ]
        , test "the toggle event on a detail produces the message with its open state" <|
            \_ ->
                withDetail
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.find [ tag "details" ]
                    |> Event.simulate (Event.custom "toggle" (Encode.object [ ( "target", Encode.object [ ( "open", Encode.bool True ) ] ) ]))
                    |> Event.expect (Main.DetailToggled "c1" "Today" True)
        , test "a failed poll leaves the page's model unchanged, makes no request and shows no error" <|
            \_ ->
                let
                    failed =
                        Main.BoardLoaded (Err Http.NetworkError)
                in
                Expect.all
                    [ \m -> Main.update failed m |> Tuple.first |> Main.encodeModel |> Expect.equal (Main.encodeModel m)
                    , \m -> Main.requestsFor m failed |> Expect.equal []
                    , \m -> Main.update failed m |> Tuple.first |> Main.view |> Query.fromHtml |> Query.hasNot [ text "rror" ]
                    ]
                    withBoard
        , test "a poll tick makes the board request with the page id" <|
            \_ ->
                Main.requestsFor model (Main.Tick (Time.millisToPosix 0))
                    |> Expect.equal [ Api.boardRequest "page-1" ]
        , test "the page loads the board on start with the page id it was given" <|
            \_ ->
                Main.requestsFor model Main.Started
                    |> Expect.equal [ Api.boardRequest "page-1" ]
        ]


model : Main.Model
model =
    Main.init { page = "page-1", report = Nothing, view = "board" } |> Tuple.first


withBoard : Main.Model
withBoard =
    Main.update (Main.BoardLoaded (Ok { seq = 1, sessions = [ session [ card ] ] })) model
        |> Tuple.first


typed : String -> String -> Main.Model
typed cardId text =
    Main.update (Main.TypedChanged cardId text) withBoard
        |> Tuple.first


cardWithDetail : Board.Card
cardWithDetail =
    { card | details = [ { title = "Today", body = "We log everything at info." } ] }


withDetail : Main.Model
withDetail =
    Main.update (Main.BoardLoaded (Ok { seq = 1, sessions = [ session [ cardWithDetail ] ] })) model
        |> Tuple.first


detailsOf : Main.Model -> Query.Single Main.Msg
detailsOf m =
    Main.view m |> Query.fromHtml |> Query.find [ tag "details" ]


viewOf : List Board.Session -> Query.Single Main.Msg
viewOf sessions =
    Main.update (Main.BoardLoaded (Ok { seq = 1, sessions = sessions })) model
        |> Tuple.first
        |> Main.view
        |> Query.fromHtml


card : Board.Card
card =
    { id = "c1"
    , source = "story-1"
    , briefing = "the server story; the docs carry on"
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , details = []
    , status = Open
    , answer = ""
    }


session : List Board.Card -> Board.Session
session cards =
    sessionIn "s1" "/work/p" cards


sessionIn : String -> String -> List Board.Card -> Board.Session
sessionIn id project cards =
    { session = id, project = project, cards = cards }
