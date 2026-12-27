module TestPage exposing (apply, boardChanged, boardChangedWith, boardLoaded, boardLoadedWith, changeReplied, connection, filedPage, flags, fresh, keyDown, keyUp, onBox, phone, replyFailed, replyLanded, replyRefused, sameRequests, stepName, storageWrite, update, viewing)

{-| What the page's tests take from Main: opening the page, applying messages,
docket's replies, storage and requests.
-}

import Api
import Board
import Expect
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import ReportStep
import Sync
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (id)


{-| What the shell says of the connection record at a page's start: nothing
kept, and a page from docket through its worker.
-}
connection : { kept : Maybe String, at : Int, how : String, served : String }
connection =
    { kept = Nothing, at = 1798207140000, how = "navigate", served = "worker" }


{-| What the page is started with when nothing differs.
-}
flags : Main.Flags
flags =
    { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = "board", unsent = Nothing, touch = False, connection = connection }


fresh : Main.Model
fresh =
    Main.init flags |> Tuple.first


{-| The page as fresh, open on a phone.
-}
phone : Main.Model
phone =
    Main.init { flags | touch = True } |> Tuple.first


update : Main.Msg -> Main.Model -> Main.Model
update msg model =
    Main.update msg model |> Tuple.first


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl update model msgs


{-| The name a report lists for the message, sent to the page as fresh.
-}
stepName : Main.Msg -> String
stepName msg =
    ReportStep.name (Main.reportStep fresh msg)


viewing : Main.Model -> Query.Single Main.Msg
viewing model =
    Main.view model |> Query.fromHtml


boardLoadedWith : Maybe String -> Result Http.Error Board.Board -> Main.Msg
boardLoadedWith tag result =
    Main.BoardLoaded tag result


{-| A first read of this board, without a tag.
-}
boardLoaded : Board.Board -> Main.Msg
boardLoaded board =
    boardLoadedWith Nothing (Ok board)


boardChangedWith : Maybe String -> Board.Board -> Main.Msg
boardChangedWith tag board =
    Main.BoardChanged tag board


{-| A change to this board, without a tag.
-}
boardChanged : Board.Board -> Main.Msg
boardChanged board =
    boardChangedWith Nothing board


changeReplied : String -> Sync.Reply -> Main.Msg
changeReplied change reply =
    Main.ChangeReplied change reply


replyLanded : String -> Int -> Main.Msg
replyLanded change seq =
    changeReplied change (Sync.Landed seq)


replyRefused : String -> String -> Main.Msg
replyRefused change why =
    changeReplied change (Sync.Refused why)


replyFailed : String -> Main.Msg
replyFailed change =
    changeReplied change Sync.Failed


{-| The message the drawn page's box sends for an event, an error when it sends
none.
-}
onBox : String -> ( String, Encode.Value ) -> Main.Model -> Result String Main.Msg
onBox box event model =
    viewing model
        |> Query.find [ id box ]
        |> Event.simulate event
        |> Event.toResult


keyDown : String -> Bool -> ( String, Encode.Value )
keyDown key shift =
    Event.custom "keydown" (Encode.object [ ( "key", Encode.string key ), ( "shiftKey", Encode.bool shift ) ])


keyUp : String -> ( String, Encode.Value )
keyUp key =
    Event.custom "keyup" (Encode.object [ ( "key", Encode.string key ), ( "shiftKey", Encode.bool False ) ])


{-| The page in the record that filing a report from this model would store, null
when none is stored. The report box is given a text so that there is a report to
file; the page does not carry the box.
-}
filedPage : Main.Scroll -> Main.Model -> Encode.Value
filedPage scroll model =
    let
        box : Maybe Main.Reporter
        box =
            (update Main.ReportOpened model).reporter
                |> Maybe.map (\reporter -> { reporter | text = "filed" })
    in
    Main.reportStoreFor { model | reporter = box } (Main.ReportScrolled scroll)
        |> List.head
        |> Maybe.andThen (Decode.decodeValue (Decode.at [ "put", "page" ] Decode.string) >> Result.toMaybe)
        |> Maybe.andThen (Decode.decodeString Decode.value >> Result.toMaybe)
        |> Maybe.withDefault Encode.null


{-| Storage after one write, done as the page's shell does it.
-}
storageWrite : Encode.Value -> List Encode.Value -> List Encode.Value
storageWrite value held =
    let
        same : String -> Encode.Value -> Bool
        same id entry =
            idOf entry == id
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
                    if same (idOf replacement) entry then
                        replacement

                    else
                        entry
                )
                held

        ( _, _, Ok id ) ->
            List.filter (not << same id) held

        _ ->
            held


idOf : Encode.Value -> String
idOf =
    Decode.decodeValue (Decode.field "id" Decode.string) >> Result.withDefault ""


{-| The requests with each body as its text, as == takes {} for any JSON object.
-}
sameRequests : List Api.Request -> List Api.Request -> Expect.Expectation
sameRequests want got =
    let
        spelled : Api.Request -> ( String, String, ( List ( String, String ), Maybe String, Maybe Float ) )
        spelled request =
            ( request.method, request.url, ( request.headers, Maybe.map (Encode.encode 0) request.body, request.timeout ) )
    in
    List.map spelled got
        |> Expect.equal (List.map spelled want)
