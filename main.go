//
// Scan a git repository and extract information from DVC files.
//
// We end up with a big table with the following columns
//
//	Commit Hash
//	Commit Date
//	Author
//	DVC file name
//	DVC path
//	DVC Hash

package main

import (
	"fmt"
	"strings"
	"time"

	git "github.com/go-git/go-git/v5"
	gito "github.com/go-git/go-git/v5/plumbing/object"
	"gopkg.in/yaml.v3"
)

// DVCFile is used to decode the DVC YAML files
type DVCFile struct {
	Outs []OutputEntry     `yaml:"outs"`
	Deps []DependencyEntry `yaml:"deps"`
	Wdir string            `yaml:"wdir,omitempty"`
	MD5  string            `yaml:"md5,omitempty"`
}

// OutputEntry is used to decode DVC YAML files
type OutputEntry struct {
	Path     string `yaml:"path"`
	MD5      string `yaml:"md5,omitempty"` // not necessarily an MD5 hash
	ETag     string `yaml:"etag,omitempty"`
	Checksum string `yaml:"checksum,omitempty"`
	Size     int64  `yaml:"size"`
	NFiles   int    `yaml:"nfiles,omitempty"`
	IsExec   bool   `yaml:"isexec,omitempty"`
	Cache    bool   `yaml:"cache,omitempty"`
	Remote   string `yaml:"remote,omitempty"`
	Persist  bool   `yaml:"persist,omitempty"`
	Desc     string `yaml:"desc,omitempty"`
}

// DependencyEntry is used to decode DVC YAML files
type DependencyEntry struct {
	Path     string `yaml:"path"`
	MD5      string `yaml:"md5,omitempty"`
	ETag     string `yaml:"etag,omitempty"`
	Checksum string `yaml:"checksum,omitempty"`
	Size     int64  `yaml:"size,omitempty"`
	NFiles   int    `yaml:"nfiles,omitempty"`
	Repo     string `yaml:"repo,omitempty"`
}

type Reference struct {
	FilePath   string
	TargetPath string
	MD5        string
}

// FindDVCFiles parses any *.dvc files in the given git commit's tree,
// and returns extracts a Reference record from each.
func FindDVCFiles(commit *gito.Commit) ([]Reference, error) {
	var result []Reference
	fileiter, err := commit.Files()
	if err != nil {
		return result, err
	}
	err = fileiter.ForEach(func(f *gito.File) error {
		if !strings.HasSuffix(f.Name, ".dvc") {
			return nil
		}
		//fmt.Println(f.Name)
		content, err := f.Contents()
		if err != nil {
			return err
		}
		//fmt.Println(content)
		var dvc DVCFile
		err = yaml.Unmarshal([]byte(content), &dvc)
		if err != nil {
			fmt.Println(err)
			return nil
		}
		if len(dvc.Outs) == 0 {
			fmt.Println("Outs has zero length", f.Name)
			fmt.Println(content)
			return nil
		}
		if len(dvc.Outs) > 1 {
			fmt.Println("Outs has length", len(dvc.Outs), f.Name)
		}
		// the decoding can be improved: Take WPath into account, munge
		// the names correctly, fallback from MD5 to also look at ETag
		// or Checksum as needed.
		//
		// track any "deps"?
		result = append(result, Reference{
			FilePath:   f.Name,
			TargetPath: dvc.Outs[0].Path,
			MD5:        dvc.Outs[0].MD5,
		})
		//fmt.Printf("DVC PATH: %s\nTARGET PATH: %s\nHash: %s\n", f.Name, dvc.Outs[0].Path, dvc.Outs[0].MD5)
		return nil
	})
	return result, err
}

func main() {
	memo := make(map[string]bool)
	repo, err := git.PlainOpen("./.git")
	if err != nil {
		fmt.Println(err)
		return
	}
	iter, err := repo.CommitObjects()
	if err != nil {
		fmt.Println(err)
		return
	}
	remotes, err := repo.Remotes()
	for _, remote := range remotes {
		conf := remote.Config()
		fmt.Printf("@prefix h: <%s/commit/> .\n", conf.URLs[0])
	}
	fmt.Printf("@prefix dvc: <local://dvc/> .\n")
	fmt.Printf("@prefix : <local://> .\n")

	iter.ForEach(func(c *gito.Commit) error {
		records, err := FindDVCFiles(c)

		fmt.Printf("h:%s a :gitCommit ;\n", c.Hash)
		for i := 0; i < c.NumParents(); i++ {
			parent, _ := c.Parent(i)
			fmt.Printf("    :parent h:%s ;\n", parent.Hash)
		}
		fmt.Printf("    :dateCreated \"%s\" ;\n", c.Committer.When.Format(time.RFC3339))
		fmt.Printf("    :committerEmail \"%s\" .\n", c.Committer.Email)
		for _, rec := range records {
			fmt.Printf("h:%s :hasDVCfile <dvc:%s> .\n", c.Hash, rec.MD5)
		}
		for _, rec := range records {
			if _, ok := memo[rec.MD5]; ok {
				continue
			}
			memo[rec.MD5] = true
			fmt.Printf("<dvc:%s> :sourcePath \"%s\" ;\n", rec.MD5, rec.FilePath)
			fmt.Printf("    :targetPath \"%s\" .\n", rec.TargetPath)
		}

		return err
	})
}
