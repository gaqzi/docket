module Main exposing (Model, Msg(..), init, main, requestsFor, update, view)

import Api
import Board exposing (Board, Card, Session, Status(..))
import Browser
import Html exposing (Html, button, div, h2, li, text, ul)
import Html.Events exposing (onClick)
import Http


type alias Model =
    { page : String
    , board : Board
    }


type Msg
    = Started
    | BoardLoaded (Result Http.Error Board)
    | AnswerPressed String String
    | SendPressed String
    | ActionDone (Result Http.Error ())


main : Program { page : String } Model Msg
main =
    Browser.element
        { init = init
        , update = update
        , view = view
        , subscriptions = always Sub.none
        }


init : { page : String } -> ( Model, Cmd Msg )
init flags =
    let
        model =
            { page = flags.page, board = { seq = 0, sessions = [] } }
    in
    ( model, commandsFor model Started )


update : Msg -> Model -> ( Model, Cmd Msg )
update msg model =
    case msg of
        BoardLoaded (Ok board) ->
            ( { model | board = board }, Cmd.none )

        _ ->
            ( model, commandsFor model msg )


{-| The requests a message sets off; update turns exactly these into commands.
-}
requestsFor : Model -> Msg -> List Api.Request
requestsFor model msg =
    case msg of
        Started ->
            [ Api.boardRequest model.page ]

        AnswerPressed card answer ->
            [ Api.answerRequest model.page card answer ]

        SendPressed session ->
            [ Api.sendRequest model.page session ]

        ActionDone (Ok ()) ->
            [ Api.boardRequest model.page ]

        ActionDone (Err _) ->
            []

        BoardLoaded _ ->
            []


commandsFor : Model -> Msg -> Cmd Msg
commandsFor model msg =
    requestsFor model msg
        |> List.map (send msg)
        |> Cmd.batch


send : Msg -> Api.Request -> Cmd Msg
send msg request =
    let
        expect =
            case msg of
                ActionDone _ ->
                    Http.expectJson BoardLoaded Board.decoder

                Started ->
                    Http.expectJson BoardLoaded Board.decoder

                _ ->
                    Http.expectWhatever ActionDone
    in
    Http.request
        { method = request.method
        , headers = List.map (\( k, v ) -> Http.header k v) request.headers
        , url = request.url
        , body = Maybe.withDefault Http.emptyBody (Maybe.map Http.jsonBody request.body)
        , expect = expect
        , timeout = Nothing
        , tracker = Nothing
        }


view : Model -> Html Msg
view model =
    div [] (List.map viewSession model.board.sessions)


viewSession : Session -> Html Msg
viewSession session =
    div []
        [ h2 [] [ text session.project ]
        , ul [] (List.map viewCard session.cards)
        , button [ onClick (SendPressed session.session) ] [ text "Send" ]
        ]


viewCard : Card -> Html Msg
viewCard card =
    li []
        (div [] [ text card.question ]
            :: viewStatus card
            :: List.map (viewOption card) card.options
        )


viewStatus : Card -> Html Msg
viewStatus card =
    case card.status of
        Open ->
            text ""

        Answered ->
            div [] [ text ("answered: " ++ card.answer) ]

        Sent ->
            div [] [ text ("sent: " ++ card.answer) ]


viewOption : Card -> String -> Html Msg
viewOption card option =
    button [ onClick (AnswerPressed card.id option) ] [ text option ]
