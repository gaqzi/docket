module Threads.EarlierCardTest exposing (suite)

import Connection.Requests as Requests
import Dict
import Expect
import Fixtures exposing (card)
import Html.Attributes
import Kit.RichText as RichText
import Main
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, id, tag)
import TestPage exposing (apply, flags, update, viewing)
import TestQuery exposing (dataPart)
import Threads.Threads as Threads
import Threads.ThreadsFixtures exposing (boardAt, changed, decodedFrom, session)


suite : Test
suite =
    describe "EarlierCard"
        [ earlierCards
        ]


earlierCards : Test
earlierCards =
    describe "the earlier card behind a follow-up's quote"
        [ test "a press on the quote asks docket for the earlier card" <|
            \_ ->
                followed
                    |> Expect.all
                        [ quoteOf "c2"
                            >> Query.find [ tag "button" ]
                            >> Event.simulate Event.click
                            >> Event.expect pressC2
                        , \m -> Main.requestsFor m pressC2 |> Expect.equal [ Requests.earlierCardRequest "page-1" "c1" ]
                        ]
        , test "a press picks nothing and changes nothing on the board, and only that quote says Loading" <|
            \_ ->
                followed
                    |> apply [ pressC2 ]
                    |> Expect.all
                        [ .board >> Expect.equal followed.board
                        , .threads >> .typed >> Expect.equal Dict.empty
                        , quoteOf "c2" >> Query.has [ exactText "Loading" ]
                        , quoteOf "c3" >> Query.hasNot [ exactText "Loading" ]
                        ]
        , describe "what the quote that asked shows after its replies"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            followed
                                |> apply row.steps
                                |> row.expect
                )
                [ { name = "the reply shows the earlier card in the quote that asked, and no other quote of it", steps = [ pressC2, loadedC2 ], expect = shownQuoteOfC2 }
                , { name = "a card with an unsent answer opens its earlier card too", steps = [ Page.ThreadsMsg (Threads.AnswerPressed "c2" "9090"), pressC2, loadedC2 ], expect = shownQuoteOfC2 }
                , { name = "a refused earlier card says why in the quote", steps = [ pressC2, refusedC2 ], expect = quoteOf "c2" >> Query.has [ exactText "Cannot reach the server" ] }
                , { name = "a good reply that comes after a refusal shows the earlier card in the open quote", steps = [ pressC2, pressC2, pressC2, refusedC2, loadedC2 ], expect = shownQuoteOfC2 }
                , { name = "a reply that comes after the quote was folded leaves it short", steps = [ pressC2, pressC2, loadedC2 ], expect = shortQuoteOfC2 }
                ]
            )
        , test "two follow-ups of one card fold independently" <|
            \_ ->
                followed
                    |> apply [ pressC2, loadedC2, Page.ThreadsMsg (Threads.EarlierPressed "c3" "c1"), Page.ThreadsMsg (Threads.EarlierLoaded "c3" (Ok earlierCard)), pressC2 ]
                    |> Expect.all
                        [ quoteOf "c2" >> Query.hasNot [ exactText "The server needs a port" ]
                        , quoteOf "c3" >> Query.has [ exactText "The server needs a port" ]
                        ]
        , describe "a press on an open quote's question line folds it and asks for nothing"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            followed
                                |> apply row.before
                                |> Expect.all
                                    [ \m -> Main.requestsFor m pressC2 |> Expect.equal []
                                    , apply [ pressC2 ] >> shortQuoteOfC2
                                    ]
                )
                [ { name = "on its way", before = [ pressC2 ] }
                , { name = "shown", before = [ pressC2, loadedC2 ] }
                , { name = "refused", before = [ pressC2, refusedC2 ] }
                ]
            )
        , describe "a press after a fold asks for the earlier card again"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            followed
                                |> apply row.before
                                |> (\m -> Main.requestsFor m pressC2)
                                |> Expect.equal [ Requests.earlierCardRequest "page-1" "c1" ]
                )
                [ { name = "after it was shown", before = [ pressC2, loadedC2, pressC2 ] }
                , { name = "after it was refused", before = [ pressC2, refusedC2, pressC2 ] }
                ]
            )
        , test "an open quote stays open over a board refresh" <|
            \_ ->
                followed
                    |> apply [ pressC2, loadedC2 ]
                    |> changed [ session [ followerCard "c2", followerCard "c3", { card | id = "c4" } ] ]
                    |> quoteOf "c2"
                    |> Query.has [ exactText "The server needs a port" ]
        , describe "a saved page holds which quotes are open and what they show"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            followed
                                |> apply row.steps
                                |> decodedFrom
                                |> Expect.all
                                    [ quoteOf "c2" >> Query.has [ exactText row.shows ]
                                    , quoteOf "c3" >> Query.hasNot [ exactText row.shows ]
                                    ]
                )
                [ { name = "on its way", steps = [ pressC2 ], shows = "Loading" }
                , { name = "shown", steps = [ pressC2, loadedC2 ], shows = "The server needs a port" }
                , { name = "refused", steps = [ pressC2, refusedC2 ], shows = "Cannot reach the server" }
                ]
            )
        ]


followerCard : String -> Snapshot.Card
followerCard cardId =
    { card | id = cardId, question = "Which host?", follows = Just { card = "c1", question = "Which port?", answer = "9090" } }


{-| A page with two open follow-ups, c2 and c3, of the sent card c1.
-}
followed : Page.Model
followed =
    update (boardAt 1 [ session [ followerCard "c2", followerCard "c3" ] ]) (Main.init { flags | page = "page-1" } |> Tuple.first)


earlierCard : Snapshot.Card
earlierCard =
    { card | status = Sent, briefing = "The server needs a port", briefingDoc = RichText.fromText "The server needs a port" }


pressC2 : Page.Msg
pressC2 =
    Page.ThreadsMsg (Threads.EarlierPressed "c2" "c1")


loadedC2 : Page.Msg
loadedC2 =
    Page.ThreadsMsg (Threads.EarlierLoaded "c2" (Ok earlierCard))


refusedC2 : Page.Msg
refusedC2 =
    Page.ThreadsMsg (Threads.EarlierLoaded "c2" (Err "Cannot reach the server"))


quoteOf : String -> Page.Model -> Query.Single Page.Msg
quoteOf cardId m =
    viewing m
        |> Query.find [ id ("card-" ++ cardId) ]
        |> Query.find [ dataPart "follows" ]


shownQuoteOfC2 : Page.Model -> Expect.Expectation
shownQuoteOfC2 =
    Expect.all
        [ quoteOf "c2"
            >> Expect.all
                [ Query.has [ exactText "The server needs a port" ]
                , Query.hasNot [ dataPart "follows-status" ]
                ]
        , quoteOf "c3" >> Query.hasNot [ exactText "The server needs a port" ]
        ]


shortQuoteOfC2 : Page.Model -> Expect.Expectation
shortQuoteOfC2 =
    quoteOf "c2"
        >> Expect.all
            [ Query.find [ tag "button" ] >> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "false") ]
            , Query.hasNot [ exactText "The server needs a port" ]
            , Query.hasNot [ dataPart "follows-status" ]
            ]
