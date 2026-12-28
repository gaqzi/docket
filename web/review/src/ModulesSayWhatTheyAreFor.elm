module ModulesSayWhatTheyAreFor exposing (rule)

{-| Every module of web/src says in its first comment what it is for.
-}

import Elm.Syntax.Node as Node exposing (Node)
import Review.Rule as Rule exposing (Error, Rule)


rule : Rule
rule =
    Rule.newModuleRuleSchemaUsingContextCreator "ModulesSayWhatTheyAreFor" (Rule.initContextCreator (\range () -> range) |> Rule.withModuleNameNode)
        |> Rule.withModuleDocumentationVisitor (\doc name -> ( check doc name, name ))
        |> Rule.fromModuleRuleSchema


check : Maybe (Node String) -> Node (List String) -> List (Error {})
check doc name =
    if doc |> Maybe.map (Node.value >> String.dropLeft 3 >> String.dropRight 2 >> String.trim) |> Maybe.withDefault "" |> String.isEmpty then
        [ Rule.error
            { message = String.join "." (Node.value name) ++ " does not say what it is for"
            , details = [ "Open the module with a comment, {-| ... -}, before the imports. Say what it is for in one sentence." ]
            }
            (Node.range name)
        ]

    else
        []
