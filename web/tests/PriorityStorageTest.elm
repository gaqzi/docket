module PriorityStorageTest exposing (suite)

{-| Priority changes kept in the page's storage. Main.unsentWritesFor gives the
writes update makes to it for a message, each as the shell takes it:
{"add": change}, {"replace": change} or {"remove": id}.
-}

import Api
import BacklogTab
import Dict
import Expect
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, tag)


suite : Test
suite =
    describe "priority changes kept across a reload"
        [ test "a change not yet confirmed is sent again at load with the same id" <|
            \_ ->
                let
                    ( kept, sent ) =
                        session |> choose "al-1" "0"

                    again : Main.Model
                    again =
                        reloaded kept
                in
                Main.requestsFor again Main.Started
                    |> Expect.equal
                        (List.map (\request -> { request | headers = [ ( "Docket-Page", "page-2" ), ( "Docket-Change", changeId request ) ] }) sent
                            ++ [ Api.boardRequest "page-2" 0 Nothing, Api.backlogRequest "page-2" ]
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

                    again : Main.Model
                    again =
                        reloaded two

                    next : List Api.Request
                    next =
                        first
                            |> List.concatMap (\request -> changesSent again (landed (changeId request)))
                in
                ( List.map .url (changesSent again Main.Started), List.map .url next )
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
                            ( List.length sent, changesSent (reloaded answered) Main.Started )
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
                            |> doing (Main.AnswerPressed "c1" "8080")
                            |> choose "al-1" "0"

                    again : Main.Model
                    again =
                        reloaded kept
                in
                again
                    |> Expect.all
                        [ \m -> changesSent m Main.Started |> List.map .url |> List.sort |> Expect.equal [ url "al-1", "/api/cards/c1/answer" ]
                        , viewing >> Query.find [ attribute (Html.Attributes.attribute "data-piece" "sync") ] >> Query.has [ exactText "Sending 2 changes…" ]
                        ]
        , test "a page restored from a report writes nothing to storage" <|
            \_ ->
                let
                    ( kept, _ ) =
                        session |> choose "al-1" "0"

                    restoring : Main.Model
                    restoring =
                        Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "backlog", unsent = stored kept, touch = False, connection = Fixtures.connection } |> Tuple.first

                    arrives : Main.Msg
                    arrives =
                        Main.ReportLoaded
                            (Ok
                                { messages = []
                                , scroll = { x = 0, y = 0 }
                                , model = Decode.decodeValue Main.modelDecoder (Main.encodeModel (Tuple.first kept)) |> Result.toMaybe
                                }
                            )
                in
                ( changesSent restoring Main.Started, Main.unsentWritesFor restoring arrives )
                    |> Expect.equal ( [], [] )
        ]


{-| A page and what its storage holds.
-}
type alias Session =
    ( Main.Model, List Encode.Value )


session : Session
session =
    ( Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "backlog", unsent = Nothing, touch = False, connection = Fixtures.connection }
        |> Tuple.first
        |> apply [ read ]
    , []
    )


doing : Main.Msg -> Session -> Session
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


reloaded : Session -> Main.Model
reloaded kept =
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "backlog", unsent = stored kept, touch = False, connection = Fixtures.connection } |> Tuple.first


{-| Sets a bead's priority by tap; the session and the changes sent.
-}
choose : String -> String -> Session -> ( Session, List Api.Request )
choose beadId digit kept =
    let
        ( opened, _ ) =
            tap (row beadId >> Query.find [ tag "button", part "priority" ]) kept
    in
    tap (Query.find [ part "choices" ] >> Query.find [ tag "button", containing [ exactText digit ] ]) opened


tap : (Query.Single Main.Msg -> Query.Single Main.Msg) -> Session -> ( Session, List Api.Request )
tap target (( model, _ ) as kept) =
    case viewing model |> target |> Event.simulate Event.click |> Event.toResult of
        Ok msg ->
            ( doing msg kept, changesSent model msg )

        Err _ ->
            ( kept, [] )


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


read : Main.Msg
read =
    Main.BacklogTabMsg
        (BacklogTab.BacklogLoaded
            (Api.backlogResult
                (Http.GoodStatus_ (metadata 200)
                    """{"projects":[{"project":"/w/alpha","name":"alpha","beads":[
                    {"id":"al-1","title":"Fix the login","status":"open","priority":2,"type":"task","labels":[],"ready":false},
                    {"id":"al-2","title":"Pick a font","status":"open","priority":2,"type":"task","labels":[],"ready":false}
                ]}]}"""
                )
            )
        )


boarded : Main.Msg
boarded =
    Main.BoardLoaded Nothing
        (Ok
            { seq = 1
            , home = ""
            , running = []
            , prefixes = []
            , units = []
            , notifications = Nothing
            , reports = []
            , schedulerOn = False
            , schedulerRuns = []
            , feed = []
            , undo = Nothing
            , sessions = [ Fixtures.session [ Fixtures.card ] ]
            }
        )


metadata : Int -> Http.Metadata
metadata code =
    { url = "", statusCode = code, statusText = "", headers = Dict.fromList [ ( "docket-seq", "1" ) ] }


landed : String -> Main.Msg
landed change =
    Main.ChangeReplied change (Sync.Landed 5)


refused : String -> Main.Msg
refused change =
    Main.ChangeReplied change (Sync.Refused "database is locked")


url : String -> String
url beadId =
    "/api/beads/" ++ beadId ++ "/priority?project=%2Fw%2Falpha"


changeId : Api.Request -> String
changeId request =
    Dict.get "Docket-Change" (Dict.fromList request.headers) |> Maybe.withDefault ""


changesSent : Main.Model -> Main.Msg -> List Api.Request
changesSent model msg =
    Main.requestsFor model msg |> List.filter (\request -> changeId request /= "")


viewing : Main.Model -> Query.Single Main.Msg
viewing model =
    Main.view model |> Query.fromHtml


row : String -> Query.Single msg -> Query.Single msg
row beadId =
    Query.find [ part "bead", containing [ exactText beadId ] ]


rowShows : String -> String -> Bool -> Main.Model -> Expect.Expectation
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
            [ Query.find [ tag "button", part "priority" ] >> Query.has [ exactText priority ]
            , Query.findAll [ part "unsent", exactText "Not sent yet" ] >> Query.count (Expect.equal marks)
            ]


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)
