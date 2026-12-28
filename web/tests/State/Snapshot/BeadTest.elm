module State.Snapshot.BeadTest exposing (suite)

import Connection.Requests as Requests
import Dict
import Expect
import Http
import Json.Decode as Decode
import State.Snapshot.Bead as Bead
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Bead"
        [ test "the decoder reads every field of a bead" <|
            \_ ->
                Decode.decodeString Bead.decoder
                    """{"id":"sh-12","title":"Ship the cart","status":"open","description":"Carts are kept a day.","design":"Use a cookie.","acceptance_criteria":"Cart survives a reload.","notes":"Asked on Monday.","labels":["triage","area:cart","ready:dispatch"]}"""
                    |> Expect.equal
                        (Ok
                            { id = "sh-12"
                            , title = "Ship the cart"
                            , status = "open"
                            , description = Just "Carts are kept a day."
                            , design = Just "Use a cookie."
                            , acceptanceCriteria = Just "Cart survives a reload."
                            , notes = Just "Asked on Monday."
                            , labels = [ "triage", "area:cart", "ready:dispatch" ]
                            }
                        )
        , test "the decoder leaves a missing field Nothing, and a bead with no labels key has no labels" <|
            \_ ->
                Decode.decodeString Bead.decoder """{"id":"bl-3.1","title":"Tag the posts","status":"closed","description":"Tags come from the front matter."}"""
                    |> Expect.equal
                        (Ok
                            { id = "bl-3.1"
                            , title = "Tag the posts"
                            , status = "closed"
                            , description = Just "Tags come from the front matter."
                            , design = Nothing
                            , acceptanceCriteria = Nothing
                            , notes = Nothing
                            , labels = []
                            }
                        )
        , test "the decoder leaves a null field Nothing" <|
            \_ ->
                Decode.decodeString Bead.decoder """{"id":"sh-1","title":"T","status":"open","description":null,"design":null,"acceptance_criteria":null,"notes":null}"""
                    |> Expect.equal
                        (Ok
                            { id = "sh-1"
                            , title = "T"
                            , status = "open"
                            , description = Nothing
                            , design = Nothing
                            , acceptanceCriteria = Nothing
                            , notes = Nothing
                            , labels = []
                            }
                        )
        , test "the decoder needs a title and a status" <|
            \_ ->
                Decode.decodeString Bead.decoder """{"id":"sh-1","status":"open"}"""
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , test "an encoded bead decodes to the same bead, every field kept and its labels in the same order" <|
            \_ ->
                let
                    bead : Bead.Bead
                    bead =
                        { id = "sh-12"
                        , title = "Ship the cart"
                        , status = "open"
                        , description = Just "Carts are kept a day."
                        , design = Just "Use a cookie."
                        , acceptanceCriteria = Just "Cart survives a reload."
                        , notes = Just "Asked on Monday."
                        , labels = [ "triage", "area:cart", "ready:dispatch" ]
                        }
                in
                Bead.encode bead
                    |> Decode.decodeValue Bead.decoder
                    |> Expect.equal (Ok bead)
        , describe "Requests.beadResult"
            [ test "a good answer is the bead" <|
                \_ ->
                    Requests.beadResult (Http.GoodStatus_ metadata """{"id":"sh-12","title":"Ship the cart","status":"open"}""")
                        |> Expect.equal
                            (Ok
                                { id = "sh-12"
                                , title = "Ship the cart"
                                , status = "open"
                                , description = Nothing
                                , design = Nothing
                                , acceptanceCriteria = Nothing
                                , notes = Nothing
                                , labels = []
                                }
                            )
            , test "a 404 answer is the server's error text" <|
                \_ ->
                    Requests.beadResult (Http.BadStatus_ { metadata | statusCode = 404 } """{"error":"sh-99 was not found in /work/shop"}""")
                        |> Expect.equal (Err "sh-99 was not found in /work/shop")
            , test "a 502 answer is the server's error text" <|
                \_ ->
                    Requests.beadResult (Http.BadStatus_ { metadata | statusCode = 502 } """{"error":"Error: database locked"}""")
                        |> Expect.equal (Err "Error: database locked")
            , test "a refusal with no error text names the status" <|
                \_ ->
                    Requests.beadResult (Http.BadStatus_ { metadata | statusCode = 500 } "oops")
                        |> Expect.equal (Err "The server refused the bead (status 500)")
            , test "a network error says the server cannot be reached" <|
                \_ ->
                    Requests.beadResult Http.NetworkError_
                        |> Expect.equal (Err "Cannot reach the server")
            , test "a good answer that is not a bead says it was not understood" <|
                \_ ->
                    Requests.beadResult (Http.GoodStatus_ metadata "[]")
                        |> Result.mapError (String.startsWith "The server's reply was not understood")
                        |> Expect.equal (Err True)
            ]
        ]


metadata : Http.Metadata
metadata =
    { url = "/api/beads/sh-12", statusCode = 200, statusText = "OK", headers = Dict.empty }
