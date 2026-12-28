module State.Snapshot.Bead exposing (Bead, decoder, encode)

{-| One bead's texts, as docket sends them when a bead is opened.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode


{-| The fields of a bead the modal shows. A field the bead lacks is Nothing, or
no labels.
-}
type alias Bead =
    { id : String
    , title : String
    , status : String
    , description : Maybe String
    , design : Maybe String
    , acceptanceCriteria : Maybe String
    , notes : Maybe String
    , labels : List String
    }


{-| Reads the JSON the server serves for a bead; a missing, null or empty field
is Nothing, and missing labels are none.
-}
decoder : Decoder Bead
decoder =
    Decode.map8 Bead
        (Decode.field "id" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "status" Decode.string)
        (optionalString "description")
        (optionalString "design")
        (optionalString "acceptance_criteria")
        (optionalString "notes")
        (Decode.oneOf [ Decode.field "labels" (Decode.list Decode.string), Decode.succeed [] ])


optionalString : String -> Decoder (Maybe String)
optionalString name =
    Decode.oneOf [ Decode.field name (Decode.nullable Decode.string), Decode.succeed Nothing ]
        |> Decode.map (Maybe.andThen nonEmpty)


nonEmpty : String -> Maybe String
nonEmpty text =
    if text == "" then
        Nothing

    else
        Just text


{-| The inverse of decoder.
-}
encode : Bead -> Encode.Value
encode bead =
    Encode.object
        ([ ( "id", Encode.string bead.id )
         , ( "title", Encode.string bead.title )
         , ( "status", Encode.string bead.status )
         , ( "labels", Encode.list Encode.string bead.labels )
         ]
            ++ List.filterMap identity
                [ optionalField "description" bead.description
                , optionalField "design" bead.design
                , optionalField "acceptance_criteria" bead.acceptanceCriteria
                , optionalField "notes" bead.notes
                ]
        )


optionalField : String -> Maybe String -> Maybe ( String, Encode.Value )
optionalField name =
    Maybe.map (\value -> ( name, Encode.string value ))
