module State.Changes.SyncFixtures exposing (Controls(..), SendButton, answer, answered, boardOf, cardShows, changes, close, controls, failed, headerCount, isSendButton, landed, loadedWith, nextBoard, open, pick, pickedOption, ready, refused, reloaded, requestsAlong, restored, savedModel, send, sendRefusals, sendRequest, sendShows, sending, sentCard, start, status, stored, storedChange, storedPick, syncLine, twoAnswered, unsentText, whole, withClosable, withdrawnCard)

import Connection.Requests as Requests
import Dict
import Expect
import Fixtures exposing (emptyBoard)
import Http
import Json.Encode as Encode
import Main
import Page.Page as Page
import Sessions.Removing as Removing
import State.Changes.Change as Change
import State.Snapshot as Snapshot exposing (Status(..))
import Test.Html.Query as Query
import Test.Html.Selector as Selector
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece, dataState)
import Threads.Threads as Threads


{-| A page loaded anew that found this in storage.
-}
reloaded : Maybe String -> Page.Model
reloaded unsent =
    Main.init { flags | page = "page-2", unsent = unsent }
        |> Tuple.first


stored : List Encode.Value -> Maybe String
stored =
    Encode.list identity >> Encode.encode 0 >> Just


storedPick : Int -> String -> String -> Encode.Value
storedPick n card value =
    storedChange n
        card
        [ ( "type", Encode.string "pick" ), ( "answer", Encode.string value ) ]
        { status = Answered, answer = value }


{-| A change of page-1 as storage holds it, made on an open card.
-}
storedChange : Int -> String -> List ( String, Encode.Value ) -> Change.Shown -> Encode.Value
storedChange n card action shows =
    let
        shown : Change.Shown -> Encode.Value
        shown s =
            Encode.object [ ( "status", Snapshot.encodeStatus s.status ), ( "answer", Encode.string s.answer ) ]
    in
    Encode.object
        [ ( "id", Encode.string ("page-1:" ++ String.fromInt n) )
        , ( "card", Encode.string card )
        , ( "action", Encode.object action )
        , ( "before", shown { status = Open, answer = "" } )
        , ( "shows", shown shows )
        ]


type alias SendButton =
    { state : String, label : String, enabled : Bool }


sending : String -> SendButton
sending label =
    { state = "sending", label = label, enabled = False }


ready : String -> SendButton
ready label =
    { state = "with answers", label = label, enabled = True }


sendShows : SendButton -> Page.Model -> Expect.Expectation
sendShows want =
    viewing >> Query.find [ dataPiece "send" ] >> isSendButton want


isSendButton : SendButton -> Query.Single Page.Msg -> Expect.Expectation
isSendButton want =
    Expect.all
        [ Query.has [ dataState want.state ]
        , Query.find [ Selector.tag "button" ] >> Query.has [ Selector.exactText want.label ]
        , Query.find [ Selector.tag "button" ] >> Query.has [ Selector.disabled (not want.enabled) ]
        ]


{-| The refusal lines of every send button, in page order.
-}
sendRefusals : List String -> Page.Model -> Expect.Expectation
sendRefusals want model =
    let
        lines : Query.Multiple Page.Msg
        lines =
            viewing model
                |> Query.findAll [ dataPart "refused" ]
    in
    lines
        |> Expect.all
            (Query.count (Expect.equal (List.length want))
                :: List.indexedMap (\i line -> Query.index i >> Query.has [ Selector.exactText line ]) want
            )


unsentText : String -> Maybe String -> Page.Model -> Expect.Expectation
unsentText cardId want model =
    let
        found : Query.Multiple Page.Msg
        found =
            viewing model
                |> Query.find [ Selector.id ("card-" ++ cardId) ]
                |> Query.findAll [ dataPart "unsent" ]
    in
    case want of
        Just line ->
            found
                |> Expect.all
                    [ Query.count (Expect.equal 1)
                    , Query.index 0 >> Query.has [ Selector.exactText line ]
                    ]

        Nothing ->
            found |> Query.count (Expect.equal 0)


type Controls
    = Locked
    | Enabled


{-| Of a card's two options, Later button, answer field and Use button, all are
disabled or none is.
-}
controls : Controls -> String -> Page.Model -> Expect.Expectation
controls want cardId =
    let
        disabled : Int
        disabled =
            case want of
                Locked ->
                    5

                Enabled ->
                    0
    in
    -- An answered card draws its controls only while the owner is on it.
    apply [ Page.ThreadsMsg (Threads.CardFocused cardId) ]
        >> viewing
        >> Query.find [ Selector.id ("card-" ++ cardId) ]
        >> Expect.all
            [ Query.findAll [ Selector.tag "button" ] >> Query.count (Expect.equal 4)
            , Query.findAll [ Selector.tag "textarea" ] >> Query.count (Expect.equal 1)
            , Query.findAll [ Selector.disabled True ] >> Query.count (Expect.equal disabled)
            ]


headerCount : String -> Page.Model -> Expect.Expectation
headerCount want =
    viewing >> Query.find [ dataPart "count" ] >> TestQuery.countReads want


send : Page.Msg
send =
    Page.ThreadsMsg (Threads.SendPressed "s1")


sendRequest : Int -> Requests.Request
sendRequest n =
    Requests.sendRequest "page-1" ("page-1:" ++ String.fromInt n) "s1"


{-| c1 and c2 answered as docket has them, c3 open.
-}
twoAnswered : Page.Model
twoAnswered =
    loadedWith Nothing [ answered "c1" "8080", answered "c2" "9090", open "c3" ]


sentCard : String -> Snapshot.Card
sentCard cardId =
    let
        card : Snapshot.Card
        card =
            answered cardId "8080"
    in
    { card | status = Sent }


withdrawnCard : String -> Snapshot.Card
withdrawnCard cardId =
    let
        card : Snapshot.Card
        card =
            open cardId
    in
    { card | status = Withdrawn }


open : String -> Snapshot.Card
open cardId =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | id = cardId }


answered : String -> String -> Snapshot.Card
answered cardId value =
    let
        card : Snapshot.Card
        card =
            open cardId
    in
    { card | status = Answered, answer = value }


boardOf : Int -> Maybe String -> List Snapshot.Card -> Snapshot.Snapshot
boardOf seq undo cards =
    { emptyBoard | seq = seq, undo = undo, sessions = [ Fixtures.session cards ] }


loadedWith : Maybe String -> List Snapshot.Card -> Page.Model
loadedWith undo cards =
    apply [ TestPage.boardLoaded (boardOf 1 undo cards) ] TestPage.fresh


start : Page.Model
start =
    loadedWith Nothing [ open "c1", open "c2", open "c3" ]


{-| s1 with c1, c2 and c3 open, and s2, whose tab can be closed.
-}
withClosable : Page.Model
withClosable =
    apply
        [ TestPage.boardLoaded
            { emptyBoard | sessions = [ Fixtures.session [ open "c1", open "c2", open "c3" ], Fixtures.closable "s2" [] ] }
        ]
        TestPage.fresh


close : Page.Msg
close =
    Page.RemovingMsg (Removing.ClosePressed "s2")


{-| A page that restored a report of another page, saved while its pick on c1
waited to be sent again.
-}
restored : Page.Model
restored =
    savedModel [ pick "c1", TestPage.replyFailed "page-0:1" ] start


{-| A page that restored the model another page saved after these messages.
-}
savedModel : List Page.Msg -> Page.Model -> Page.Model
savedModel msgs base =
    restoring { messages = [], scroll = { x = 0, y = 0 }, model = Just (apply msgs { base | page = "page-0" }) }


restoring : Page.Report -> Page.Model
restoring report =
    Main.init { flags | page = "page-1", report = Just "r1" }
        |> Tuple.first
        |> apply [ Page.ReportLoaded (Ok report) ]


pick : String -> Page.Msg
pick cardId =
    Page.ThreadsMsg (Threads.AnswerPressed cardId "8080")


landed : Int -> Int -> Page.Msg
landed n seq =
    TestPage.replyLanded ("page-1:" ++ String.fromInt n) seq


failed : Int -> Page.Msg
failed n =
    TestPage.replyFailed ("page-1:" ++ String.fromInt n)


refused : Int -> String -> Page.Msg
refused n why =
    TestPage.changeReplied ("page-1:" ++ String.fromInt n)
        (Requests.changeResult (status 409 (Encode.encode 0 (Encode.object [ ( "error", Encode.string why ) ]))))


status : Int -> String -> Http.Response String
status code body =
    Http.BadStatus_ { url = "", statusCode = code, statusText = "", headers = Dict.empty } body


changes : Int -> List Snapshot.Card -> Page.Msg
changes seq cards =
    TestPage.boardChanged (boardOf seq Nothing cards)


whole : Int -> List Snapshot.Card -> Page.Msg
whole seq cards =
    TestPage.boardLoaded (boardOf seq Nothing cards)


answer : Int -> String -> String -> Requests.Request
answer n card value =
    Requests.answerRequest "page-1" ("page-1:" ++ String.fromInt n) card value


{-| The snapshot request of a page whose snapshot is at seq 1.
-}
nextBoard : Requests.Request
nextBoard =
    Requests.boardRequest "page-1" 1 Nothing


{-| The requests each message sets off, in turn.
-}
requestsAlong : List Page.Msg -> Page.Model -> List (List Requests.Request)
requestsAlong msgs model =
    List.foldl (\msg ( m, soFar ) -> ( apply [ msg ] m, Main.requestsFor m msg :: soFar )) ( model, [] ) msgs
        |> Tuple.second
        |> List.reverse


cardShows : String -> String -> Int -> Page.Model -> Expect.Expectation
cardShows cardId state unsent =
    viewing
        >> Query.find [ Selector.id ("card-" ++ cardId) ]
        >> Expect.all
            [ Query.has [ dataState state ]
            , Query.findAll [ dataPart "unsent", Selector.exactText "Not sent yet" ] >> Query.count (Expect.equal unsent)
            , Query.findAll [ dataPart "unsent" ] >> Query.count (Expect.equal unsent)
            ]


pickedOption : String -> String -> Page.Model -> Expect.Expectation
pickedOption cardId label =
    viewing
        >> Query.find [ Selector.id ("card-" ++ cardId) ]
        >> Query.find [ Selector.class "option-picked" ]
        >> Query.has [ Selector.text label ]


syncLine : Maybe String -> Page.Model -> Expect.Expectation
syncLine want model =
    case want of
        Just line ->
            viewing model
                |> Query.find [ dataPiece "sync" ]
                |> Query.children []
                |> Query.index 0
                |> Query.has [ Selector.text line ]

        Nothing ->
            viewing model
                |> Query.findAll [ dataPiece "sync" ]
                |> Query.count (Expect.equal 0)
