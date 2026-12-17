module MainTest exposing (suite)

import Api
import Board exposing (Status(..))
import Expect
import Html.Attributes
import Json.Encode as Encode
import Main
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, disabled, id, tag, text)


suite : Test
suite =
    describe "Main"
        [ test "a card shows its question, recommendation and why" <|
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
        , test "a source shows its blocks" <|
            \_ ->
                viewOf [ session [ card ] ]
                    |> Query.has [ text "Blocks: the server story; the docs carry on" ]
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
        , test "the page loads the board on start with the page id it was given" <|
            \_ ->
                Main.requestsFor model Main.Started
                    |> Expect.equal [ Api.boardRequest "page-1" ]
        ]


model : Main.Model
model =
    Main.init { page = "page-1" } |> Tuple.first


withBoard : Main.Model
withBoard =
    Main.update (Main.BoardLoaded (Ok { seq = 1, sessions = [ session [ card ] ] })) model
        |> Tuple.first


typed : String -> String -> Main.Model
typed cardId text =
    Main.update (Main.TypedChanged cardId text) withBoard
        |> Tuple.first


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
    , blocks = "the server story; the docs carry on"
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
    { session = "s1", project = "/work/p", cards = cards }
