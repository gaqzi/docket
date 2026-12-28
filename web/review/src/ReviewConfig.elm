module ReviewConfig exposing (config)

{-| The elm-review rules for docket's page, run with script/fmt.

The rule packages are the ones most Elm projects use, from elm-review's
author, plus the rules that look at performance: tail-call recursion,
recursive update calls and Html.Lazy calls that cannot memoize.

-}

import AreasMayUse
import ModulesSayWhatTheyAreFor
import NoConfusingPrefixOperator
import NoDebug.Log
import NoDebug.TodoOrToString
import NoDeprecated
import NoExposingEverything
import NoImportingEverything
import NoMissingSubscriptionsCall
import NoMissingTypeAnnotation
import NoMissingTypeAnnotationInLetIn
import NoMissingTypeExpose
import NoPrematureLetComputation
import NoRecursiveUpdate
import NoUnoptimizedRecursion
import NoUnused.CustomTypeConstructorArgs
import NoUnused.CustomTypeConstructors
import NoUnused.Dependencies
import NoUnused.Exports
import NoUnused.Parameters
import NoUnused.Patterns
import NoUnused.Variables
import NoUselessSubscriptions
import Review.Rule as Rule exposing (Rule)
import Simplify
import UseMemoizedLazyLambda


config : List Rule
config =
    [ NoUnused.CustomTypeConstructors.rule []
    , NoUnused.CustomTypeConstructorArgs.rule
        |> Rule.ignoreErrorsForDirectories [ "tests/" ]
    , NoUnused.Dependencies.rule
    , NoUnused.Exports.rule
    , NoUnused.Parameters.rule
    , NoUnused.Patterns.rule
    , NoUnused.Variables.rule
    , Simplify.rule Simplify.defaults
    , NoConfusingPrefixOperator.rule
    , NoDeprecated.rule NoDeprecated.defaults
    , NoExposingEverything.rule
    , NoImportingEverything.rule []
    , NoMissingTypeAnnotation.rule
    , NoMissingTypeAnnotationInLetIn.rule
    , NoMissingTypeExpose.rule
    , NoPrematureLetComputation.rule
    , NoDebug.Log.rule
    , NoDebug.TodoOrToString.rule
    , NoUnoptimizedRecursion.rule (NoUnoptimizedRecursion.optOutWithComment "IGNORE TCO")
    , NoRecursiveUpdate.rule
    , NoUselessSubscriptions.rule
    , NoMissingSubscriptionsCall.rule
        |> Rule.ignoreErrorsForDirectories [ "tests/" ]
    , UseMemoizedLazyLambda.rule
    , ModulesSayWhatTheyAreFor.rule
        |> Rule.ignoreErrorsForDirectories [ "tests/" ]
    , AreasMayUse.rule
        |> Rule.ignoreErrorsForDirectories [ "tests/" ]
    ]
