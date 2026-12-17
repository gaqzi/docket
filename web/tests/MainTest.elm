module MainTest exposing (suite)

import Api
import Board exposing (Status(..))
import Expect
import Main
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (containing, tag, text)


suite : Test
suite =
    describe "Main"
        [ test "an open card shows its question and one button per option" <|
            \_ ->
                viewOf { seq = 1, sessions = [ session [ card ] ] }
                    |> Query.findAll [ tag "button" ]
                    |> Query.count (Expect.equal 3)
        , test "an open card's buttons are labelled with the options" <|
            \_ ->
                viewOf { seq = 1, sessions = [ session [ card ] ] }
                    |> Expect.all
                        [ Query.has [ text "Which port?" ]
                        , Query.has [ tag "button", text "8080" ]
                        , Query.has [ tag "button", containing [ text "9090" ] ]
                        ]
        , test "an answered card shows answered: and the option" <|
            \_ ->
                viewOf { seq = 2, sessions = [ session [ { card | status = Answered, answer = "9090" } ] ] }
                    |> Query.has [ text "answered: 9090" ]
        , test "a sent card shows sent: and the answer" <|
            \_ ->
                viewOf { seq = 3, sessions = [ session [ { card | status = Sent, answer = "9090" } ] ] }
                    |> Query.has [ text "sent: 9090" ]
        , test "each session has one Send button" <|
            \_ ->
                viewOf
                    { seq = 1
                    , sessions =
                        [ session []
                        , { session = "s2", project = "/work/q", cards = [] }
                        ]
                    }
                    |> Query.findAll [ tag "button", containing [ text "Send" ] ]
                    |> Query.count (Expect.equal 2)
        , test "pressing an option button produces the message that answers the card" <|
            \_ ->
                viewOf { seq = 1, sessions = [ session [ card ] ] }
                    |> Query.find [ tag "button", containing [ text "9090" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.AnswerPressed "c1" "9090")
        , test "pressing Send produces the message that sends the session" <|
            \_ ->
                viewOf { seq = 1, sessions = [ session [] ] }
                    |> Query.find [ tag "button", containing [ text "Send" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.SendPressed "s1")
        , test "pressing an option makes the answer request with the page id the page started with" <|
            \_ ->
                Main.requestsFor model (Main.AnswerPressed "c1" "9090")
                    |> Expect.equal [ Api.answerRequest "page-1" "c1" "9090" ]
        , test "pressing Send makes the send request with the page id" <|
            \_ ->
                Main.requestsFor model (Main.SendPressed "s1")
                    |> Expect.equal [ Api.sendRequest "page-1" "s1" ]
        , test "a completed action re-fetches the board" <|
            \_ ->
                Main.requestsFor model (Main.ActionDone (Ok ()))
                    |> Expect.equal [ Api.boardRequest "page-1" ]
        , test "a loaded board is shown" <|
            \_ ->
                Main.update (Main.BoardLoaded (Ok { seq = 1, sessions = [ session [ card ] ] })) model
                    |> Tuple.first
                    |> Main.view
                    |> Query.fromHtml
                    |> Query.has [ text "Which port?" ]
        , test "the page loads the board on start with the page id it was given" <|
            \_ ->
                Main.requestsFor model Main.Started
                    |> Expect.equal [ Api.boardRequest "page-1" ]
        ]


model : Main.Model
model =
    Main.init { page = "page-1" } |> Tuple.first


viewOf board =
    Main.update (Main.BoardLoaded (Ok board)) model
        |> Tuple.first
        |> Main.view
        |> Query.fromHtml


card : Board.Card
card =
    { id = "c1"
    , source = "story-1"
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , status = Open
    , answer = ""
    }


session : List Board.Card -> Board.Session
session cards =
    { session = "s1", project = "/work/p", cards = cards }
