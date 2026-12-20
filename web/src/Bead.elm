module Bead exposing (Bead, decoder, encode)

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode


{-| The parts of a bead the panel shows. A part the bead lacks is Nothing.
-}
type alias Bead =
    { id : String
    , title : String
    , status : String
    , description : Maybe String
    , design : Maybe String
    , acceptanceCriteria : Maybe String
    , notes : Maybe String
    }


{-| Reads the JSON the server serves for a bead; a missing, null or empty part is Nothing.
-}
decoder : Decoder Bead
decoder =
    Decode.map7 Bead
        (Decode.field "id" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "status" Decode.string)
        (optionalString "description")
        (optionalString "design")
        (optionalString "acceptance_criteria")
        (optionalString "notes")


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
