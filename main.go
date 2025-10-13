package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/Masterminds/semver/v3"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

const (
	TimeFormat     = "20060102150405"
	CommitIDLength = 12
)

func parseArgs() (string, plumbing.ReferenceName) {
	dir, _ := os.Getwd()
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	commitId := plumbing.HEAD
	if len(os.Args) > 2 {
		commitId = plumbing.ReferenceName(os.Args[2])
	}
	return dir, commitId
}

func openRepo(dir string) *git.Repository {
	fs := osfs.New(dir + "/" + git.GitDirName)
	storage := filesystem.NewStorage(fs, cache.NewObjectLRUDefault())
	repo, err := git.Open(storage, memfs.New())
	if err != nil {
		log.Fatal(fmt.Errorf("error opening repository: %w", err))
	}
	return repo
}

func getCommit(repo *git.Repository, commitId plumbing.ReferenceName) *object.Commit {
	ref, err := repo.Reference(commitId, true)
	if err != nil {
		log.Fatal(fmt.Errorf("error getting reference: %w", err))
	}
	if ref.Type() != plumbing.HashReference {
		log.Fatal(fmt.Sprintf("Invalid reference type: %s", ref.Type().String()))
	}
	commit, err := repo.CommitObject(ref.Hash())
	if err != nil {
		log.Fatal(fmt.Errorf("error getting commit object: %w", err))
	}
	return commit
}

func getTags(repo *git.Repository) map[plumbing.Hash]*semver.Version {
	iter, err := repo.Tags()
	if err != nil {
		log.Fatal(fmt.Errorf("error getting tags: %w", err))
	}
	var results = make(map[plumbing.Hash]*semver.Version)
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		var tagCommit *object.Commit
		tagCommit, err = repo.CommitObject(ref.Hash())
		if errors.Is(err, plumbing.ErrObjectNotFound) {
			var tag *object.Tag
			tag, err = repo.TagObject(ref.Hash())
			if err != nil {
				return fmt.Errorf("error getting tag %s object: %w", ref.Name(), err)
			}
			tagCommit, err = tag.Commit()
		}
		if err != nil {
			return fmt.Errorf("error getting commit of tag %s object: %w", ref.Name(), err)
		}
		name := ref.Name().Short()
		var version *semver.Version
		version, err = semver.NewVersion(name)
		if err != nil {
			fmt.Fprintln(os.Stderr, fmt.Sprintf("invalid tag name %s: %v", name, err))
			return nil
		}
		results[tagCommit.ID()] = version
		return nil
	})
	if err != nil {
		log.Fatal(fmt.Errorf("error iterating tags: %w", err))
	}
	return results
}

func getMaxVersion(commit *object.Commit, tags map[plumbing.Hash]*semver.Version) *semver.Version {
	history := object.NewCommitPreorderIter(commit, nil, nil)
	i := 0
	for {
		i++
		item, err := history.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatal(fmt.Errorf("error iterating tags: %w", err))
		}
		v, ok := tags[item.ID()]
		if ok {
			return v
		}
	}
	log.Fatal("no version found")
	return nil
}

func getVersion(repo *git.Repository, commitId plumbing.ReferenceName) string {
	commit := getCommit(repo, commitId)
	tags := getTags(repo)
	version := getMaxVersion(commit, tags)
	nextVersion := version.IncPatch()
	ts := commit.Committer.When.UTC().Format(TimeFormat)
	shortCommitId := commit.ID().String()[:CommitIDLength]
	return fmt.Sprintf("v%s-0.%s-%s", nextVersion, ts, shortCommitId)
}

func main() {
	dir, commitId := parseArgs()
	repo := openRepo(dir)
	version := getVersion(repo, commitId)
	println(version)
}
