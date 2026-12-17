module BoardTest exposing (suite)

import Board exposing (Status(..))
import Expect
import Json.Decode as Decode
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Board.decoder"
        [ test "decodes the GET /api/board reply with its seq, sessions and cards" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":3,"sessions":[{"session":"s1","project":"/work/p","cards":[
                          {"id":"c1","source":"story-1","question":"Which port?","options":["8080","9090"],"status":"open","answer":""}
                        ]}]}
                        """

                    want =
                        { seq = 3
                        , sessions =
                            [ { session = "s1"
                              , project = "/work/p"
                              , cards =
                                    [ { id = "c1"
                                      , source = "story-1"
                                      , question = "Which port?"
                                      , options = [ "8080", "9090" ]
                                      , status = Open
                                      , answer = ""
                                      }
                                    ]
                              }
                            ]
                        }
                in
                Decode.decodeString Board.decoder json
                    |> Expect.equal (Ok want)
        , test "decodes an empty board" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":0,"sessions":[]}"""
                    |> Expect.equal (Ok { seq = 0, sessions = [] })
        , test "decodes the statuses answered and sent with their answer" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":5,"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q1","options":["x"],"status":"answered","answer":"x"},
                          {"id":"c2","source":"a","question":"Q2","options":["y"],"status":"sent","answer":"y"}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map (\c -> ( c.status, c.answer )))
                    |> Expect.equal (Ok [ ( Answered, "x" ), ( Sent, "y" ) ])
        , test "rejects a card whose status is unknown" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":1,"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q","options":[],"status":"bogus","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        ]
