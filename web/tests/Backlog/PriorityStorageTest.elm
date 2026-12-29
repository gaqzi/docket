module Backlog.PriorityStorageTest exposing (suite)

{-| Priority changes kept in the page's storage. Main.unsentWritesFor gives the
writes update makes to it for a message, each as the shell takes it:
{"add": change}, {"replace": change} or {"remove": id}.
-}

import Backlog.BacklogSection as BacklogSection
import Connection.Requests as Requests
import Dict
import Expect
import Fixtures exposing (emptyBoard)
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, exactText, tag)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart)
import Threads.Threads as Threads


suite : Test
suite =
    describe "priority changes kept across a reload"
        [ test "a change not yet confirmed is sent again at load with the same id" <|
            \_ ->
                let
                    ( kept, sent ) =
                        session |> choose "al-1" "0"

                    again : Page.Model
                    again =
                        reloaded kept
                in
                Main.requestsFor again Page.Started
                    |> Expect.equal
                        (List.map (\request -> { request | headers = [ ( "Docket-Page", "page-2" ), ( "Docket-Change", changeId request ) ] }) sent
                            ++ [ Requests.boardRequest "page-2" 0 Nothing, Requests.backlogRequest "page-2" ]
                        )
        , test "it shows as not sent on the first read after the reload" <|
            \_ ->
                session
                    |> choose "al-1" "0"
                    |> Tuple.first
                    |> reloaded
                    |> apply [ read ]
                    |> rowShows "al-1" "P0" True
        , test "two changes are sent again one at a time, in the order made" <|
            \_ ->
                let
                    ( one, first ) =
                        session |> choose "al-1" "0"

                    ( two, _ ) =
                        one |> choose "al-2" "1"

                    again : Page.Model
                    again =
                        reloaded two

                    next : List Requests.Request
                    next =
                        first
                            |> List.concatMap (\request -> changesSent again (landed (changeId request)))
                in
                ( List.map .url (changesSent again Page.Started), List.map .url next )
                    |> Expect.equal ( [ url "al-1" ], [ url "al-2" ] )
        , describe "a change docket has answered is gone from storage"
            (List.map
                (\answer ->
                    test answer.name <|
                        \_ ->
                            let
                                ( kept, sent ) =
                                    session |> choose "al-1" "0"

                                answered : Session
                                answered =
                                    List.foldl (\request -> doing (answer.reply (changeId request))) kept sent
                            in
                            ( List.length sent, changesSent (reloaded answered) Page.Started )
                                |> Expect.equal ( 1, [] )
                )
                [ { name = "once it is taken", reply = landed }
                , { name = "once it is refused", reply = refused }
                ]
            )
        , test "a kept change refused before the first read shows its reason on the bead" <|
            \_ ->
                let
                    ( kept, sent ) =
                        session |> choose "al-1" "0"
                in
                reloaded kept
                    |> apply (List.map (changeId >> refused) sent)
                    |> apply [ read ]
                    |> viewing
                    |> row "al-1"
                    |> Query.has [ exactText "Not applied: database is locked" ]
        , test "a thread's change and a priority change are both kept, and each sent by its own queue" <|
            \_ ->
                let
                    ( kept, _ ) =
                        session
                            |> Tuple.mapFirst (apply [ boarded ])
                            |> doing (Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080"))
                            |> choose "al-1" "0"

                    again : Page.Model
                    again =
                        reloaded kept
                in
                again
                    |> Expect.all
                        [ \m -> changesSent m Page.Started |> List.map .url |> List.sort |> Expect.equal [ url "al-1", "/api/threads/c1/answer" ]
                        , viewing >> Query.find [ attribute (Html.Attributes.attribute "data-piece" "sync") ] >> Query.has [ exactText "Sending 2 changes…" ]
                        ]
        , test "a page restored from a report writes nothing to storage" <|
            \_ ->
                let
                    ( kept, _ ) =
                        session |> choose "al-1" "0"

                    restoring : Page.Model
                    restoring =
                        Main.init { flags | page = "page-2", report = Just "r1", view = "backlog", unsent = stored kept } |> Tuple.first

                    arrives : Page.Msg
                    arrives =
                        Page.ReportLoaded
                            (Ok
                                { messages = []
                                , scroll = { x = 0, y = 0 }
                                , model = Decode.decodeValue Page.modelDecoder (Page.encodeModel (Tuple.first kept)) |> Result.toMaybe
                                }
                            )
                in
                ( changesSent restoring Page.Started, Main.unsentWritesFor restoring arrives )
                    |> Expect.equal ( [], [] )
        ]


{-| A page and what its storage holds.
-}
type alias Session =
    ( Page.Model, List Encode.Value )


session : Session
session =
    ( Main.init { flags | view = "backlog" }
        |> Tuple.first
        |> apply [ read ]
    , []
    )


doing : Page.Msg -> Session -> Session
doing msg ( model, held ) =
    ( apply [ msg ] model, List.foldl write held (Main.unsentWritesFor model msg) )


{-| Storage after one write, done as the page's shell does it.
-}
write : Encode.Value -> List Encode.Value -> List Encode.Value
write value held =
    let
        idOf : Encode.Value -> String
        idOf =
            Decode.decodeValue (Decode.field "id" Decode.string) >> Result.withDefault ""
    in
    case
        ( Decode.decodeValue (Decode.field "add" Decode.value) value
        , Decode.decodeValue (Decode.field "replace" Decode.value) value
        , Decode.decodeValue (Decode.field "remove" Decode.string) value
        )
    of
        ( Ok added, _, _ ) ->
            held ++ [ added ]

        ( _, Ok replacement, _ ) ->
            List.map
                (\entry ->
                    if idOf entry == idOf replacement then
                        replacement

                    else
                        entry
                )
                held

        ( _, _, Ok gone ) ->
            List.filter (\entry -> idOf entry /= gone) held

        _ ->
            held


stored : Session -> Maybe String
stored ( _, held ) =
    Just (Encode.encode 0 (Encode.list identity held))


reloaded : Session -> Page.Model
reloaded kept =
    Main.init { flags | page = "page-2", view = "backlog", unsent = stored kept } |> Tuple.first


{-| Sets a bead's priority by tap; the session and the changes sent.
-}
choose : String -> String -> Session -> ( Session, List Requests.Request )
choose beadId digit kept =
    let
        ( opened, _ ) =
            tap (row beadId >> Query.find [ tag "button", dataPart "priority" ]) kept
    in
    tap (Query.find [ dataPart "choices" ] >> Query.find [ tag "button", containing [ exactText digit ] ]) opened


tap : (Query.Single Page.Msg -> Query.Single Page.Msg) -> Session -> ( Session, List Requests.Request )
tap target (( model, _ ) as kept) =
    case viewing model |> target |> Event.simulate Event.click |> Event.toResult of
        Ok msg ->
            ( doing msg kept, changesSent model msg )

        Err _ ->
            ( kept, [] )


read : Page.Msg
read =
    Page.BacklogSectionMsg
        (BacklogSection.BacklogLoaded
            (Requests.backlogResult
                (Http.GoodStatus_ (metadata 200)
                    """{"projects":[{"project":"/w/alpha","name":"alpha","beads":[
                    {"id":"al-1","title":"Fix the login","status":"open","priority":2,"type":"task","labels":[],"ready":false},
                    {"id":"al-2","title":"Pick a font","status":"open","priority":2,"type":"task","labels":[],"ready":false}
                ]}]}"""
                )
            )
        )


boarded : Page.Msg
boarded =
    TestPage.boardLoaded
        { emptyBoard | sessions = [ Fixtures.session [ Fixtures.card ] ] }


metadata : Int -> Http.Metadata
metadata code =
    { url = "", statusCode = code, statusText = "", headers = Dict.fromList [ ( "docket-seq", "1" ) ] }


landed : String -> Page.Msg
landed change =
    TestPage.replyLanded change 5


refused : String -> Page.Msg
refused change =
    TestPage.replyRefused change "database is locked"


url : String -> String
url beadId =
    "/api/beads/" ++ beadId ++ "/priority?project=%2Fw%2Falpha"


changeId : Requests.Request -> String
changeId request =
    Dict.get "Docket-Change" (Dict.fromList request.headers) |> Maybe.withDefault ""


changesSent : Page.Model -> Page.Msg -> List Requests.Request
changesSent model msg =
    Main.requestsFor model msg |> List.filter (\request -> changeId request /= "")


row : String -> Query.Single msg -> Query.Single msg
row beadId =
    Query.find [ dataPart "bead", containing [ exactText beadId ] ]


rowShows : String -> String -> Bool -> Page.Model -> Expect.Expectation
rowShows beadId priority unsent =
    let
        marks : Int
        marks =
            if unsent then
                1

            else
                0
    in
    viewing
        >> row beadId
        >> Expect.all
            [ Query.find [ tag "button", dataPart "priority" ] >> Query.has [ exactText priority ]
            , Query.findAll [ dataPart "unsent", exactText "Not sent yet" ] >> Query.count (Expect.equal marks)
            ]
